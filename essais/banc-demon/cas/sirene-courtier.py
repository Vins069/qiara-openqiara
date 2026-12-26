"""G-01 : détecteur instantané, alarme intégrée armée. La sirène sonne et s'arrête sans attendre Home Assistant."""
from banc import *

for etat in ["sans MQTT", "courtier en marche", "courtier arrêté", "courtier muet"]:
    c = None if etat == "sans MQTT" else Courtier()
    d = Demon(courtier=c)
    d.pret()
    d.armer()
    if etat == "courtier arrêté":
        d.coupe_courtier()
    elif etat == "courtier muet":
        c.muet = True
    t = d.mcu.envoie("pir 0")
    r = d.mcu.attend(ALERTE, t, 40)
    bon(f"{etat} : la sirène finit par sonner", r != JAMAIS, s(r))
    bon(f"{etat} : elle sonne en moins d'une seconde", r < 1, s(r))
    # la personne tape son code aussitôt, pendant que d'autres détecteurs parlent
    for ordre in ("porte 0", "pir 1", "porte 1"):
        d.mcu.envoie(ordre)
    time.sleep(0.3)
    t = d.mcu.envoie("kpd 0")
    r = d.mcu.attend(ARRET, t, 40)
    bon(f"{etat} : le clavier finit par la faire taire", r != JAMAIS, s(r))
    bon(f"{etat} : il la fait taire en moins d'une seconde", r < 1, s(r))
    bon(f"{etat} : alarme désarmée ensuite", attend(lambda: d.alarme() == "disarmed", 15))
    d.arrete()
    d.mcu.p.kill()
    if c and c.l:
        c.arrete()
fin()
