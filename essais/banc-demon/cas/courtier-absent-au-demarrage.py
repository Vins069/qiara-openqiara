"""Coupure de courant : la caméra démarre avant Home Assistant."""
from banc import *

c = Courtier()
c.arrete()
d = Demon(courtier=c)
t = d.pret()
defaut("G-04 (V21)", "alarme prête en moins de 10 s sans courtier", t < 10, s(t))
d.armer()
bon("elle s'arme sans courtier", d.alarme() == "armed_away")
d.rend_courtier()
attend(lambda: c.sur("openqiara/alarm/state"), 15)
bon("au retour du courtier, l'état de l'alarme est le bon", c.retenus.get("openqiara/alarm/state") == "armed_away", c.retenus.get("openqiara/alarm/state"))
bon("et les détecteurs sont annoncés", any(k.startswith("homeassistant/binary_sensor/") for k in c.retenus))
panneau = attend(lambda: any(k.startswith("homeassistant/alarm_control_panel/") for k in c.retenus), 20)
bon("et le panneau d'alarme est annoncé", panneau)
t = c.pousse("openqiara/alarm/set", "DISARM")
bon("un ordre de Home Assistant est exécuté", attend(lambda: d.alarme() == "disarmed", 10))
fin()
