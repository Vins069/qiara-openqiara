"""R1-05, D-020 : mode Alarmo, une porte s'ouvre et se referme pendant une coupure, puis la personne tape son code. Au
retour : l'état « fermée » seul, rien qui puisse faire sonner Alarmo, un avis daté du passage, et l'avis du code (D-004)."""
import datetime

from banc import *

PORTE, PIR, AVIS, PERDU, HA = "openqiara/sensor/1/state", "openqiara/sensor/2/state", "openqiara/sensor/missed", "openqiara/alarm/lost_order", "198.51.100.7"


def route(genre):
    subprocess.run(["ip", "route", "replace", genre, HA, "table", "local"] + (["dev", "lo"] if genre == "local" else []), check=True)


def ouvertures(depuis):
    return [json.loads(v).get("open") for v in c.sur(PORTE, depuis)]


def avis(depuis):
    r = c.sur(AVIS, depuis)
    return json.loads(r[-1]) if r else {"changes": []}


route("local")
c = Courtier(hote=HA)
d = Demon(mode="alarmo", courtier=c)
d.pret()
attend(lambda: c.abonne("alarmo/state"), 10)
c.pousse("alarmo/state", "armed_away", retenir=True)
bon("l'entité est annoncée", attend(lambda: "homeassistant/sensor/openqiara_missed_changes/config" in c.retenus, 10))
for ordre in ("porte 0", "porte 1"):
    t = time.time()
    d.mcu.envoie(ordre)
    attend(lambda: c.sur(PORTE, t), 5)
bon("liaison en marche : les deux changements passent, sans avis", c.sur(PORTE) and not c.sur(AVIS), c.sur(AVIS))

for genre in ("courtier arrêté", "Wi-Fi muet 8 s"):
    t = time.time()
    if genre == "courtier arrêté":
        d.coupe_courtier()
    else:
        route("blackhole")
    heure = time.time()
    for ordre in ("porte 0", "porte 1", "pir 0", "pir 1"):
        d.mcu.envoie(ordre)
        time.sleep(0.4)
    d.mcu.envoie("kpd 0")
    if genre == "courtier arrêté":
        time.sleep(3)
        d.rend_courtier()
    else:
        time.sleep(max(0, t + 8 - time.time()))
        route("local")
    attend(lambda: [x["change"] for x in avis(t)["changes"]][-1:] == ["mouvement"] and c.sur(PERDU, t), 45)
    time.sleep(6)
    bon(f"{genre} : au retour, la porte est fermée et rien d'autre n'est rejoué", ouvertures(t) and not any(ouvertures(t)), c.sur(PORTE, t))
    bon(f"{genre} : aucun mouvement rejoué", not any(json.loads(v).get("motion") for v in c.sur(PIR, t)), c.sur(PIR, t))
    a = avis(t)
    a["changes"] = a["changes"][-3:]        # deux coupures à moins d'une minute : un seul avis pour les deux
    vus = [(x["sensor"], x["change"]) for x in a["changes"]]
    bon(f"{genre} : l'avis dit tout, dans l'ordre", vus == [("OpenQiara DWS 1", "ouverture"), ("OpenQiara DWS 1", "fermeture"), ("OpenQiara PIR 2", "mouvement")], a)
    bon(f"{genre} : à la bonne heure", a["changes"] and abs(datetime.datetime.fromisoformat(a["changes"][0]["at"].replace("Z", "+00:00")).timestamp() - heure) < 2.5, a["changes"][:1])
    bon(f"{genre} : le code tapé reste oublié, avec son avis", not c.sur("alarmo/command", t) and '"DISARM"' in " ".join(c.sur(PERDU, t)), c.sur(PERDU, t))
fin()
