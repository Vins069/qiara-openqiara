"""G-21 : /data pleine. L'état de l'alarme n'est pas gardé : Home Assistant le sait, et l'écriture est refaite seule."""
from banc import *

ETAT, FICHIER = "openqiara/alarm/unsaved", "/data/openqiara_alarm.json"


def garde():
    with open(FICHIER) as f:
        return json.load(f)["state"]


c = Courtier()
d = Demon(courtier=c)
d.pret()
d.armer()
bon("armée, et c'est écrit", garde() == "armed_away", garde())
bon("rien à signaler", attend(lambda: c.retenus.get(ETAT) == "OFF", 5), c.retenus.get(ETAT))
with open("/data/bourrage", "wb", 0) as f:
    try:
        while True:
            f.write(b"x" * 4096)
    except OSError:
        pass
t = time.time()
d.mcu.envoie("kpd 0")
bon("/data pleine : le clavier désarme et la sirène se tait", d.mcu.attend(ARRET, t, 5) < 1)
bon("Home Assistant apprend que ce n'est pas gardé", attend(lambda: c.retenus.get(ETAT) == "ON", 5), c.retenus.get(ETAT))
bon("le fichier d'avant est intact", garde() == "armed_away", garde())
os.remove("/data/bourrage")
bon("place rendue : l'état est écrit tout seul", attend(lambda: garde() == "disarmed", 40), garde())
bon("et Home Assistant le sait", attend(lambda: c.retenus.get(ETAT) == "OFF", 5), c.retenus.get(ETAT))
d.arrete(signal.SIGKILL)
d = Demon(courtier=c, garder=True, mcu=d.mcu)
d.pret()
bon("après une relance, l'alarme est restée désarmée", d.alarme() == "disarmed", d.alarme())
fin()
