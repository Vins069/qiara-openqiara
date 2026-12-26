#!/usr/bin/env python3
# Essai de la page web d'OpenQIARA Claude dans un vrai navigateur (Chromium, par Playwright).
#
# La page (openqiara/web/static/index.html) est servie par un faux serveur local qui joue la caméra ;
# l'essai regarde ce que la page affiche et ce qu'elle envoie. Aucune caméra n'est contactée.
#
#   python3 essais/page-web/essai-page.py [chemin de index.html]
#
# Il faut Python 3 et Playwright avec Chromium (pip install playwright ; playwright install chromium). Avec Go, la page
# est aussi servie par le vrai serveur, pour l'essai du cadre.
# Code de sortie : 0 si tout passe, 1 sinon. Cet essai n'est pas lancé par « go test ».
import http.server
import json
import os
import shutil
import subprocess
import sys
import tempfile
import threading

from playwright.sync_api import sync_playwright

ICI = os.path.dirname(os.path.abspath(__file__))
PAGE = sys.argv[1] if len(sys.argv) > 1 else os.path.join(ICI, '..', '..', 'openqiara', 'web', 'static', 'index.html')
HTML = open(PAGE, 'rb').read()
S = {}  # état du faux serveur, changé par les essais


class Camera(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def out(self, o, code=200, typ='application/json'):
        b = o if isinstance(o, bytes) else json.dumps(o).encode()
        self.send_response(code)
        self.send_header('Content-Type', typ)
        self.send_header('Content-Length', str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def do_GET(self):
        p = self.path
        S['gets'].append(p)
        if p == '/':
            return self.out(HTML, typ='text/html; charset=utf-8')
        if p == '/piege':
            return self.out(S['piege'], typ='text/html; charset=utf-8')
        if p.endswith('/config'):
            return self.out({'mqtt': {'broker': 'tcp://h:1883'}, 'homekit': {}, 'alarm': S.get('alarme', {}), 'web': {'enabled': True},
                             'update': {'auto': False}, 'admin': {}})
        if p.endswith('/update/signed'):
            if S['mode'] != 'claude':
                return self.out({'error': 'non configurée'}, 503)
            r = {'enabled': S['on'], 'repo': 'x/y', 'channel': 'stable', 'interval_hours': 12,
                 'available': S.get('avail', True),
                 'status': S.get('status', {'active': True, 'result': 'a-jour', 'last_check': '2026-12-24T00:05:00+01:00'})}
            if 'boot' in S:  # V19 : réglage et état du script de démarrage (absents d'une version plus ancienne)
                r['boot_script'] = S['boot']
                r['boot_script_state'] = S.get('boot_etat', 'disponible')
            return self.out(r)
        if p.endswith('/api/v1/alarm'):
            return self.out({'state': S.get('etat', 'disarmed')})
        if p.endswith('/api/v1/update'):
            # ce que répond la V19 sans interroger GitHub : rien à proposer
            return self.out({'current': 'v19', 'latest': {}, 'update_needed': False, 'checked_at': ''})
        self.out({} if 'sensors' not in p else S.get('capteurs', []))

    def do_PUT(self):
        n = int(self.headers.get('Content-Length', 0))
        b = json.loads(self.rfile.read(n) or b'{}')
        S['puts'].append((self.path.split('/api/v1')[-1], b))
        if self.path.endswith('/update/signed'):
            if S.get('ko'):
                return self.out({'error': 'refus essai'}, 409)
            if 'enabled' in b:
                S['on'] = b['enabled']
            if 'boot_script' in b:
                S['boot'] = b['boot_script']
        if self.path.endswith('/commands/alarm') and S.get('refus'):
            return self.out({'error': S['refus']}, 503)
        self.out(S.get('reponses', {}).get(self.path.split('/api/v1')[-1], {}))

    do_POST = do_PUT


srv = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Camera)
URL = 'http://127.0.0.1:%d/' % srv.server_address[1]
threading.Thread(target=srv.serve_forever, daemon=True).start()
echecs = 0


def dit(nom, ok):
    global echecs
    print('ok   ' if ok else 'ECHEC', nom)
    echecs += not ok


def maj():
    return [x for x in S['puts'] if 'update' in x[0]]


with sync_playwright() as pw:
    nav = pw.chromium.launch()

    def page():
        g = nav.new_page(viewport={'width': 420, 'height': 900})
        externes = []
        g.on('request', lambda r: externes.append(r.url) if not r.url.startswith(URL) else None)
        g.goto(URL)
        g.wait_for_timeout(500)
        g.externes = externes
        return g

    def texte(g, ident):
        return g.evaluate("document.getElementById('%s').textContent" % ident)

    def valeur(g):
        return g.evaluate("document.getElementById('cfg-update-auto').value")

    def enregistrer(g):
        g.evaluate("document.getElementById('cfg-save-all').click()")
        g.wait_for_timeout(400)

    # --- mise à jour signée : affichage et enregistrement (V19) ---
    S.update(mode='claude', on=True, puts=[], gets=[])
    g = page()
    dit('signée active : affichée « Activée »', valeur(g) == 'true')
    dit('état « À jour » affiché', 'À jour' in texte(g, 'cfg-update-state'))
    dit("la page n'appelle aucune adresse extérieure", g.externes == [])
    dit("bandeau de mise à jour de l'amont absent", not g.is_visible('#update-banner'))
    enregistrer(g)
    dit('enregistrer sans changer : aucun ordre de mise à jour', maj() == [])
    g.evaluate("document.getElementById('cfg-update-auto').value='false'")
    enregistrer(g)
    dit('couper : /update/signed seulement', maj() == [('/update/signed', {'enabled': False})])
    dit('message de succès', 'sauvegard' in texte(g, 'cfg-msg'))
    S['ko'] = 1
    S['puts'] = []
    g.evaluate("document.getElementById('cfg-update-auto').value='true'")
    enregistrer(g)
    dit('refus affiché', 'refus essai' in texte(g, 'cfg-msg'))
    S['ko'] = 0
    enregistrer(g)
    dit('nouvel essai après refus renvoyé', S['on'] is True)

    # --- coupée : plus d'état « À jour » à l'écran ---
    S.update(on=False, puts=[])
    g = page()
    dit('coupée : affichée « Désactivée », sans état « À jour »', valeur(g) == 'false' and 'À jour' not in texte(g, 'cfg-update-state'))

    # --- horloge de la caméra pas à l'heure (E3-10) ---
    S.update(on=True, status={'active': True, 'result': 'echec-reseau', 'last_check': '1970-01-01T00:20:00Z',
                              'message': "lecture du manifeste impossible : horloge de la caméra pas à l'heure ? Elle indique le 01/01/1970 à 00:20 UTC"})
    g = page()
    etat = texte(g, 'cfg-update-state')
    dit('horloge pas à l’heure : dit en clair', 'Dépôt injoignable' in etat and 'horloge de la caméra pas à l’heure' in etat)
    dit('pas de date de 1970 affichée', '1970' not in etat)
    S['status'] = {'active': True, 'result': 'echec-reseau', 'last_check': '2026-12-24T00:05:00+01:00', 'message': 'lecture du manifeste impossible : réponse HTTP 404'}
    g = page()
    dit("autre panne du dépôt : pas un mot de l'horloge", 'horloge' not in texte(g, 'cfg-update-state'))
    S.pop('status')

    # --- script de démarrage (boot.sh) : réglage coupé d'origine, état affiché, envoi du seul changement (E2-03) ---
    def boot(g):
        return g.evaluate("document.getElementById('cfg-bootscript-auto').value")

    def montre(g):  # le bloc est-il affiché dans l'onglet Configuration (qui n'est pas forcément l'onglet ouvert)
        return g.evaluate("document.getElementById('cfg-bootscript').style.display") != 'none'

    S.update(mode='claude', on=True, puts=[])
    g = page()
    dit('version sans le réglage : rien de plus à l’écran', not montre(g))
    S.update(boot=False, boot_etat='disponible', puts=[])
    g = page()
    dit('script de démarrage : affiché, « laissé tel quel »', montre(g) and boot(g) == 'false')
    etat = texte(g, 'cfg-bootscript-state')
    dit('état « plus récent, pas installé » dit en clair', 'plus récent' in etat and 'pas installé' in etat)
    enregistrer(g)
    dit('enregistrer sans changer : le réglage n’est pas envoyé', maj() == [])
    g.evaluate("document.getElementById('cfg-bootscript-auto').value='true'")
    enregistrer(g)
    dit('activer : boot_script seul, par /update/signed', maj() == [('/update/signed', {'boot_script': True})])
    S['puts'] = []
    enregistrer(g)
    dit('second enregistrement : rien de renvoyé', maj() == [])
    g.evaluate("document.getElementById('cfg-bootscript-auto').value='false'")
    g.evaluate("document.getElementById('cfg-update-auto').value='false'")
    enregistrer(g)
    dit('deux changements : un seul envoi', maj() == [('/update/signed', {'enabled': False, 'boot_script': False})])
    S.update(on=True, boot=True, puts=[])
    for e, mot in [('a-jour', 'à jour'), ('personnel', 'jamais touché'), ('remplace', 'prochain démarrage'),
                   ('attente', 'pas encore validée'), ('erreur', 'journal'), ('inconnu', 'pas encore regardé'), ('etat-futur', 'etat-futur')]:
        S['boot_etat'] = e
        g = page()
        dit('état « %s » affiché' % e, mot in texte(g, 'cfg-bootscript-state') and boot(g) == 'true')
    S.update(avail=False)
    g = page()
    dit('mise à jour signée indisponible : réglage du script caché', not montre(g))
    S.pop('avail'); S.pop('boot'); S.pop('boot_etat')

    # --- état inconnu (réponse 503) : rien n'est envoyé ---
    S.update(mode='amont', puts=[])
    g = page()
    dit('état inconnu (503) : liste grisée, message',
        g.evaluate("document.getElementById('cfg-update-auto').disabled") and 'inconnu' in texte(g, 'cfg-update-help'))
    enregistrer(g)
    dit('état inconnu : aucun ordre de mise à jour envoyé', maj() == [])
    S['mode'] = 'claude'
    g.evaluate('loadConfig()')
    g.wait_for_timeout(300)
    dit('retour à la normale', valeur(g) == 'true' and not g.evaluate("document.getElementById('cfg-update-auto').disabled"))

    # --- libellé de capteur piégé (X-07) : un nom ne s'exécute jamais ---
    for lab in ['Porte', '" onmouseover=window.__x=1 a="', '" autofocus tabindex=0 onfocus=window.__x=1 a="',
                "');window.__x=1;('", '<img src=x onerror=window.__x=1>', '\\\');window.__x=1//']:
        S['capteurs'] = [{'id': 7, 'type': 'DWS', 'label': lab, 'open': False, 'reachable': True, 'battery': 90}]
        S['puts'] = []
        g = nav.new_page()
        questions = []
        g.on('dialog', lambda d: (questions.append((d.message, d.default_value)), d.accept('Nouveau nom')))
        g.goto(URL)
        g.wait_for_timeout(500)
        g.evaluate("document.querySelectorAll('#sensors-list *').forEach(e => e.dispatchEvent(new MouseEvent('mouseover', {bubbles: true})))")
        dit('libellé %r : rien ne s’exécute' % lab, not g.evaluate('window.__x || 0'))
        dit('libellé %r : affiché tel quel' % lab, g.evaluate("document.querySelector('#sensors-list .card-title').textContent") == lab)
        g.click('[title=Renommer]')
        g.wait_for_timeout(300)
        dit('libellé %r : « Renommer » le propose et envoie le nouveau' % lab,
            questions == [('Nouveau nom du capteur :', lab)] and ('/sensors/7', {'label': 'Nouveau nom'}) in S['puts']
            and not g.evaluate('window.__x || 0'))
        g.close()
    S.pop('capteurs')

    # --- l'alarme dit vrai (G-02, G-03) ---
    def averti(g):
        return g.evaluate("(e => !!e && e.style.display !== 'none')(document.getElementById('alarm-restart'))")

    S.update(puts=[], etat='disarmed')
    g = page()
    enregistrer(g)
    dit('enregistrer sans rien changer : aucun redémarrage demandé', texte(g, 'cfg-msg') == 'Configuration sauvegardée.')
    dit('mode en service : pas d’avertissement', not averti(g))
    S['refus'] = 'ordre non transmis : essai'
    g.click('[data-tab=alarm]')
    g.click("button[onclick=\"setAlarm('arm_away')\"]")
    g.wait_for_timeout(300)
    dit('ordre non transmis : erreur affichée, pas « armée »',
        'non transmis' in texte(g, 'alarm-msg') and texte(g, 'alarm-state-label') == 'Désarmé')
    S.pop('refus')
    S['reponses'] = {'/config/alarm': {'ok': True, 'restart_required': True}, '/config/mqtt': {'ok': True, 'reboot_required': True}}
    enregistrer(g)
    m = texte(g, 'cfg-msg')
    dit('mode changé : redémarrage demandé, et « rien ne s’arme avant »', 'Redémarrez' in m and 'MQTT' in m and 'rien ne s’arme avant' in m)
    dit('mode changé : averti dans l’onglet Alarme', averti(g))
    S.pop('reponses')
    S['alarme'] = {'mode': 'standalone', 'restart_required': True}
    dit('page rouverte avant le redémarrage : toujours averti', averti(page()))
    S.pop('alarme')

    # --- la page servie par le vrai serveur : dans un cadre d'un autre site (X-08, D-005) ---
    def cadre(permis):
        """(la page est-elle dans le cadre, ordres reçus par la caméra après un clic sur « Désarmer » dans le cadre,
        ordres reçus depuis la page ouverte normalement)"""
        p = subprocess.Popen([SERVEUR, '-test.run', 'TestPageServie'], cwd=WEB, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                             text=True, env=dict(os.environ, OQ_CADRE='1' if permis else ''))
        adresse, ordres = None, []
        for l in p.stdout:
            if l.startswith('PAGE '):
                adresse = 'http://%s/' % l.split()[1]
                break
        if not adresse:
            return None, [], []
        threading.Thread(target=lambda: [ordres.append(l.split()[1]) for l in p.stdout if l.startswith('ORDRE ')], daemon=True).start()
        S['piege'] = ('<h1>Autre site</h1><iframe src="%s" style="width:1000px;height:900px"></iframe>' % adresse).encode()
        g = nav.new_page(viewport={'width': 1100, 'height': 1000})
        g.goto(URL.replace('127.0.0.1', 'localhost') + 'piege')  # localhost et 127.0.0.1 : deux sites différents
        g.wait_for_timeout(1000)
        dedans = [f for f in g.frames if f != g.main_frame and f.query_selector('#tab-alarm')]
        if dedans:
            dedans[0].click('[data-tab=alarm]')
            dedans[0].click("button[onclick=\"setAlarm('disarm')\"]")
            g.wait_for_timeout(500)
        caches = list(ordres)
        g.close()
        g = nav.new_page()
        g.goto(adresse)
        g.click('[data-tab=alarm]')
        g.click("button[onclick=\"setAlarm('disarm')\"]")
        g.wait_for_timeout(500)
        g.close()
        p.stdin.close()
        p.wait(20)
        return bool(dedans), caches, ordres[len(caches):]

    if shutil.which('go'):
        WEB = os.path.join(ICI, '..', '..', 'openqiara', 'internal', 'web')
        tmp = tempfile.TemporaryDirectory()
        SERVEUR = os.path.join(tmp.name, 'page-servie')
        subprocess.run(['go', 'test', '-tags', 'essaipage', '-c', '-o', SERVEUR, '.'], cwd=WEB, check=True)
        dedans, caches, francs = cadre(False)
        dit('autre site : la page ne s’affiche pas dans un cadre, aucun clic détourné', dedans is False and caches == [])
        dit('la page ouverte normalement commande toujours l’alarme', francs == ['disarm'])
        dedans, _, francs = cadre(True)
        dit('web.allow_framing : le cadre est permis, la page commande toujours', dedans is True and francs == ['disarm'])
    else:
        print('ignoré : Go absent, la page dans un cadre n’est pas essayée')
    nav.close()

print('%d échec(s)' % echecs)
sys.exit(1 if echecs else 0)
