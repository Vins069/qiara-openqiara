#!/usr/bin/env python3
# Essai de la page web d'OpenQIARA Claude dans un vrai navigateur (Chromium, par Playwright).
#
# La page (openqiara/web/static/index.html) est servie par un faux serveur local qui joue la caméra ;
# l'essai regarde ce que la page affiche et ce qu'elle envoie. Aucune caméra n'est contactée.
#
#   python3 essais/page-web/essai-page.py [chemin de index.html]
#
# Il faut Python 3 et Playwright avec Chromium (pip install playwright ; playwright install chromium).
# Code de sortie : 0 si tout passe, 1 sinon. Cet essai n'est pas lancé par « go test ».
import http.server
import json
import os
import sys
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
        if p.endswith('/config'):
            return self.out({'mqtt': {'broker': 'tcp://h:1883'}, 'homekit': {}, 'alarm': {}, 'web': {'enabled': True},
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
        if p.endswith('/api/v1/update'):
            # ce que répond la V19 sans interroger GitHub : rien à proposer
            return self.out({'current': 'v19', 'latest': {}, 'update_needed': False, 'checked_at': ''})
        self.out({} if 'sensors' not in p else [])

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
        self.out({})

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
    nav.close()

print('%d échec(s)' % echecs)
sys.exit(1 if echecs else 0)
