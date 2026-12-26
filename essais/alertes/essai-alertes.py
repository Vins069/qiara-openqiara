# Lit les 4 paquets, compare les identifiants au code, rend les modèles du paquet V20 avec des filtres d'imitation.
# Usage : python3 essais/alertes/essai-alertes.py <racine du dépôt>   (il faut PyYAML et Jinja2 ; aucun Home Assistant)
import sys, re, glob, datetime as dt, yaml, jinja2, unicodedata, subprocess
code = sys.argv[1]; ko = []
def check(n, c):
    print(('ok  ' if c else 'KO  ') + n); c or ko.append(n)
def slug(s): return re.sub(r'[^a-z0-9]+', '_', unicodedata.normalize('NFKD', s).encode('ascii','ignore').decode().lower()).strip('_')
paquets = sorted(glob.glob(code + '/home-assistant/packages/*.yaml'))
docs = {p: yaml.safe_load(open(p)) for p in paquets}
check('4 paquets lus', len(docs) == 4)
ids = [a['id'] for d in docs.values() for a in d['automation']]
check('identifiants d\'automatisation uniques (%d)' % len(ids), len(ids) == len(set(ids)))
go = subprocess.run("cat %s/openqiara/internal/mqtt/*.go %s/openqiara/cmd/openqiarad/*.go" % (code, code), shell=True, capture_output=True, text=True).stdout
noms = {slug(n) for n in re.findall(r'Name:\s*"([^"]+)"', go)}
plan = set()
memoires = {k for d in docs.values() for dom in ('input_boolean','input_datetime','input_text') for k in d.get(dom, {})}
for p in paquets:
    for dom, obj in sorted(set(re.findall(r'\b(sensor|binary_sensor|input_boolean|input_datetime|input_text)\.(openqiara_[a-z0-9_]+)', open(p).read()))):
        if dom.startswith('input_'): check('%s.%s définie dans un paquet' % (dom, obj), obj in memoires)
        elif obj.startswith('openqiara_camera_'):
            o = obj[len('openqiara_camera_'):]
            check('%s.%s : %s' % (dom, obj, 'plan (lot 3)' if o in plan else 'code'), o in noms or o in plan)
etiquettes = set(re.findall(r'sigupdate\.Res\w+:\s*"([^"]+)"', go))
# modèles
env = jinja2.Environment()
env.filters['as_datetime'] = lambda s: dt.datetime.fromisoformat(s.replace('Z', '+00:00'))
env.filters['as_local'] = lambda d: d
now = dt.datetime(2026, 12, 25, 12, 0)
def as_timestamp(v, d=None):
    try: return (v if isinstance(v, dt.datetime) else dt.datetime.fromisoformat(str(v))).timestamp()
    except ValueError: return d
env.filters['as_timestamp'] = as_timestamp
etats = {}
def r(t, **k): return env.from_string(t).render(states=lambda e: etats.get(e, 'unknown'), now=lambda: now, as_timestamp=as_timestamp, **k).strip()
v20 = {a['id']: a for a in docs[code + '/home-assistant/packages/openqiara_claude_v20_alertes.yaml']['automation']}
attrs = {}
env.globals['state_attr'] = lambda e, a: attrs.get((e, a))
# 1
t = v20['openqiara_video_sans_image']['actions'][0]['data']['message']
m = r(t); check('vidéo : message rendu, sans motif', '25/12 12:00' in m and 'Motif' not in m)
attrs['binary_sensor.openqiara_camera_video_sans_image', 'dernier_motif'] = 'motif-essai'
check('vidéo : motif affiché', 'motif-essai' in r(t))
# liste qui arrête le compte : chaque état cité existe dans le code
arret = v20['openqiara_maj_attente_suivi']['actions'][0]['choose'][1]['conditions'][0]['state']
check('mise à jour : états d\'arrêt connus du code (%d)' % len(arret), set(arret) <= etiquettes)
t = v20['openqiara_maj_attente_3_jours']['actions'][3]['data']['message']
check('mise à jour : sans raison, renvoi à la page', 'La raison précise' in r(t))
attrs['sensor.openqiara_camera_mise_a_jour_signee', 'raison'] = 'alarme armée'
check('mise à jour : raison affichée', 'Raison : alarme armée.' in r(t))
# 2
a = v20['openqiara_maj_attente_3_jours']; c = a['actions'][2]['value_template']
for j, att in ((1, 'False'), (4, 'True')):
    etats['input_datetime.openqiara_claude_maj_en_attente_depuis'] = str(now - dt.timedelta(days=j))
    check('mise à jour : attente de %d j -> %s' % (j, att), r(c) == att)
s = v20['openqiara_maj_attente_suivi']['actions'][0]['choose'][0]['conditions'][0]['value_template']
etats['sensor.openqiara_camera_mise_a_jour_signee'] = 'En attente (alarme, essai, QIARA Plus ou flux vidéo)'
check('mise à jour : « En attente » reconnu', r(s) == 'True')
# 3 et 4 : sans « trigger », pour servir aussi au démarrage de Home Assistant
class S:
    def __init__(s, state, **a): s.state, s.attributes = state, a
for i in ('openqiara_avis_de_coupure', 'openqiara_ordre_sans_effet'):
    d = v20[i]['triggers']
    check('%s : déclencheurs état et démarrage' % i, {t['trigger'] for t in d} == {'state', 'homeassistant'}
          and any(t.get('event') == 'start' for t in d))
    check('%s : aucun modèle ne lit « trigger »' % i, 'trigger.' not in str(v20[i]))
def pose(e, s):
    etats[e] = s.state
    for k in [k for k in attrs if k[0] == e]: del attrs[k]
    attrs.update({(e, k): v for k, v in s.attributes.items()})
# 3
a = v20['openqiara_avis_de_coupure']; c = a['conditions'][0]['value_template']; sig = a['actions'][0]['data']['value']; d = a['actions'][1]['data']
def avis(s, t): pose('sensor.openqiara_camera_changements_pendant_la_coupure', s); return r(t)
def memorise(s): etats['input_text.openqiara_claude_dernier_avis_de_coupure'] = avis(s, sig)
s = S('Porte : ouverture le 25/12 à 18 h 02', changes=[{'sensor':'Porte','change':'ouverture'}], dropped=2)
check('coupure : avis neuf signalé', avis(s, c) == 'True')
memorise(s)
check('coupure : même avis non redit', avis(s, c) == 'False')
check('coupure : inconnu ignoré', avis(S('unknown'), c) == 'False')
check('coupure : titre ouverture', 'OUVERTURE' in avis(s, d['title']))
check('coupure : titre sans ouverture', 'OUVERTURE' not in avis(S('x', changes=[{'change':'mouvement'}]), d['title']))
s = S('x', changes=[{'sensor':'Porte','change':'ouverture','at':'2026-12-25T18:02:00+00:00'}], dropped=2)
m = avis(s, d['message']); check('coupure : texte et nombre laissé de côté', '25/12 à 18:02' in m and '2 changement' in m)
for nom, titre, l in (('urgence seule', 'URGENCE', ['urgence']), ('sabotage seul', 'SABOTAGE', ['sabotage']),
                      ('urgence après cinq mouvements', 'URGENCE', ['mouvement'] * 5 + ['urgence'])):
    s = S('x', changes=[{'sensor':'Clavier','change':x} for x in l])
    m = avis(s, d['message']).lower()
    check('coupure : %s, titre' % nom, titre in avis(s, d['title']))
    check('coupure : %s, message' % nom, titre.lower() in m and m.find(titre.lower()) < (m.find('mouvement') if 'mouvement' in m else len(m)))
check('coupure : heure inconnue dite', 'heure inconnue' in avis(S('x', changes=[{'sensor':'Porte','change':'sabotage'}]), d['message']))
# R6-13 : deux avis longs au même état coupé ; le second ajoute une urgence
long = ('Porte : ouverture le 25/12 à 18 h 02, ' * 8)[:250]
l = [{'sensor':'Porte','change':'ouverture'}] * 5 + [{'sensor':'Salon','change':'mouvement'}]
s1 = S(long, changes=l, dropped=0); s2 = S(long, changes=l + [{'sensor':'Clavier','change':'urgence'}], dropped=0)
check('coupure : long avis signalé', avis(s1, c) == 'True'); memorise(s1)
check('coupure : long avis non redit', avis(s1, c) == 'False')
check('coupure : urgence ajoutée à un long avis signalée', avis(s2, c) == 'True'); memorise(s2)
check('coupure : mémoire sous 255 caractères', len(etats['input_text.openqiara_claude_dernier_avis_de_coupure']) <= 255)
check('coupure : second long avis non redit', avis(s2, c) == 'False')
# 4
a = v20['openqiara_ordre_sans_effet']; c = a['conditions'][0]['value_template']; sig = a['actions'][0]['data']['value']; msg = a['actions'][1]['data']['message']
def ordre(s, t): pose('sensor.openqiara_camera_dernier_ordre_non_transmis', s); return r(t)
for nom, s, mot in (('daté', S('2026-12-25T18:02:00+00:00', order='DISARM', reason='not_sent', count=1, at='2026-12-25T18:02:00+00:00'), '25/12 à 18:02'),
                    ('inconnu avec ordre', S('unknown', order='ARM_AWAY', reason='no_answer', count=1), 'heure inconnue')):
    check('ordre (%s) signalé' % nom, ordre(s, c) == 'True')
    check('ordre (%s) : message' % nom, mot in ordre(s, msg))
    etats['input_text.openqiara_claude_dernier_ordre_perdu'] = ordre(s, sig)
    check('ordre (%s) non redit' % nom, ordre(s, c) == 'False')
check('ordre : sans attribut, rien', ordre(S('unknown'), c) == 'False')
print(len(ko), 'échec(s)'); sys.exit(1 if ko else 0)
