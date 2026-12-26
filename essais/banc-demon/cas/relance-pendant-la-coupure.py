"""R1-12, D-020, D-004 : mode Alarmo, box éteinte longtemps. Le surveillant redémarre la caméra après 15 minutes ; ce qui
s'est passé avant doit quand même être dit au retour, avec son heure, puis plus jamais. Ni un fichier abîmé, ni /data
pleine n'empêchent de démarrer ou de prévenir. Ici le programme est arrêté puis relancé, la caméra n'est pas redémarrée."""
import datetime

from banc import *

AVIS, PERDU, FICHIER = "openqiara/sensor/missed", "openqiara/alarm/lost_order", "/data/openqiara_avis.json"
PORTE, SALON, CLAVIER = "OpenQiara DWS 1", "OpenQiara PIR 2", "OpenQiara KPD 4"


def dernier(sujet, depuis):
    r = c.sur(sujet, depuis)
    return json.loads(r[-1]) if r else {}


def ecart(at, instant):
    return abs(datetime.datetime.fromisoformat(at.replace("Z", "+00:00")).timestamp() - instant) if at else JAMAIS


def relance(sig):
    d.arrete(sig)
    n = Demon(mode="alarmo", courtier=c, garder=True, mcu=d.mcu)
    n.pret()
    return n


c = Courtier()
d = Demon(mode="alarmo", courtier=c)
d.pret()
attend(lambda: c.abonne("alarmo/state"), 10)
c.pousse("alarmo/state", "armed_away", retenir=True)
time.sleep(1)
bon("rien à dire : aucun fichier sur la carte", not os.path.exists(FICHIER))

t = time.time()
d.coupe_courtier()
heures = [time.time()]
d.mcu.envoie("porte 0")
time.sleep(1.5)
for ordre in ("porte 1", "pir 0", "kpd 3", "kpd 0"):
    d.mcu.envoie(ordre)
    time.sleep(0.5)
code = time.time() - 0.5
time.sleep(3)
d = relance(signal.SIGTERM)                 # le redémarrage de la caméra prévient d'abord les programmes
time.sleep(2)
heures.append(time.time())
d.mcu.envoie("porte 0")
time.sleep(1.5)
d = relance(signal.SIGKILL)                 # et une coupure de courant, non
d.rend_courtier()
attend(lambda: c.sur(AVIS, t) and c.sur(PERDU, t), 20)
a, o = dernier(AVIS, t), dernier(PERDU, t)
vus = [(x["sensor"], x["change"]) for x in a.get("changes", [])]
bon("deux relances pendant la coupure : l'avis dit tout, dans l'ordre", vus == [(PORTE, "ouverture"), (PORTE, "fermeture"), (SALON, "mouvement"), (CLAVIER, "urgence"), (PORTE, "ouverture")], a)
bon("à la bonne heure", len(vus) == 5 and ecart(a["changes"][0].get("at"), heures[0]) < 2.5 and ecart(a["changes"][4].get("at"), heures[1]) < 2.5, a)
bon("le code tapé avant la relance est signalé, à la bonne heure", o.get("order") == "DISARM" and o.get("reason") == "not_sent" and o.get("count") == 1 and ecart(o.get("at"), code) < 2.5, o)
bon("et il n'est jamais envoyé à Alarmo", not c.sur("alarmo/command", t), c.sur("alarmo/command", t))
bon("Q-01 : l'urgence appuyée pendant la coupure n'est pas rejouée", not c.sur("openqiara/sensor/4/notice", t), c.sur("openqiara/sensor/4/notice", t))
bon("une fois dit, le fichier est effacé", attend(lambda: not os.path.exists(FICHIER), 15))
t = time.time()
d = relance(signal.SIGKILL)
time.sleep(3)
bon("et rien n'est redit à la relance suivante", not c.sur(AVIS, t) and not c.sur(PERDU, t), c.sur(AVIS, t) + c.sur(PERDU, t))

d.arrete()
with open(FICHIER, "w") as f:
    f.write('{"changes": [{"sen')           # fichier abîmé
d = Demon(mode="alarmo", courtier=c, garder=True, mcu=d.mcu)
bon("fichier abîmé : le programme démarre normalement", d.pret(60) < 20)
with open("/data/bourrage", "wb", 0) as f:
    try:
        while True:
            f.write(b"x" * 4096)
    except OSError:
        pass
t = time.time()
d.coupe_courtier()
for ordre in ("porte 1", "porte 0", "kpd 0"):
    d.mcu.envoie(ordre)
    time.sleep(0.5)
bon("/data pleine : c'est au journal, une fois", attend(lambda: d.journal("not kept", t), 15) and len(d.journal("not kept", t)) == 1, d.journal("not kept", t))
d.rend_courtier()
attend(lambda: c.sur(AVIS, t) and c.sur(PERDU, t), 20)
bon("/data pleine : les deux avis arrivent quand même", "ouverture" in [x["change"] for x in dernier(AVIS, t).get("changes", [])] and dernier(PERDU, t).get("order") == "DISARM", (dernier(AVIS, t), dernier(PERDU, t)))
os.remove("/data/bourrage")
fin()
