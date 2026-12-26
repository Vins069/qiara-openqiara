"""D-004 : Home Assistant redémarre, le courtier reste en marche (cas courant : Mosquitto est à part). L'ordre du clavier
part, personne ne l'écoute : Home Assistant doit l'apprendre à son retour. Son état passe par homeassistant/status."""
from banc import *

O, PERDU, HA = "alarmo/command", "openqiara/alarm/lost_order", "homeassistant/status"
c = Courtier()
d = Demon(mode="alarmo", courtier=c)
d.pret()
attend(lambda: c.abonne("alarmo/state") and c.sur("homeassistant/sensor/openqiara_alarm_lost_order/config"), 10)
d.mcu.envoie("kpd 1")
bon("Home Assistant en marche : l'ordre passe", attend(lambda: c.sur(O) == ["ARM_AWAY"], 5))
c.pousse("alarmo/state", "armed_away", retenir=True)
time.sleep(1)
bon("et rien n'est signalé", not c.sur(PERDU), c.sur(PERDU))
c.pousse(HA, "offline")
time.sleep(0.3)
d.mcu.envoie("kpd 0")
bon("Home Assistant arrêté : l'ordre est signalé non transmis, et l'avis l'attend",
    attend(lambda: '"order":"DISARM"' in c.retenus.get(PERDU, ""), 5), c.retenus.get(PERDU))
for ordre in ("porte 0", "porte 1"):
    d.mcu.envoie(ordre)
    time.sleep(0.3)
bon("une porte ouverte et refermée pendant ce temps est signalée aussi", attend(lambda: '"fermeture"' in c.retenus.get("openqiara/sensor/missed", ""), 5), c.retenus.get("openqiara/sensor/missed"))
c.pousse(HA, "online")
time.sleep(0.3)
t = time.time()
d.mcu.envoie("kpd 1")
attend(lambda: c.sur(O, t), 5)
time.sleep(1)
bon("Home Assistant revenu : l'ordre suivant passe, sans nouvel avis", c.sur(O, t) == ["ARM_AWAY"] and not c.sur(PERDU, t), c.sur(PERDU, t))

# son « online » est arrivé pendant une absence de la caméra : on ne le croit pas arrêté pour toujours
c.pousse(HA, "offline")
d.coupe_courtier()
d.rend_courtier()
attend(lambda: c.abonne(HA), 10)
t = time.time()
d.mcu.envoie("kpd 0")
attend(lambda: c.sur(O, t), 5)
time.sleep(1)
bon("après une coupure, pas de faux avis", c.sur(O, t) == ["DISARM"] and not c.sur(PERDU, t), c.sur(PERDU, t))
fin()
