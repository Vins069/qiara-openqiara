"""Mode Alarmo : un ordre reçu de Home Assistant sur openqiara/alarm/set est relayé à Alarmo, même si d'autres messages
arrivent dans la foulée. La liaison ne doit pas tomber et l'ordre ne doit pas être dit « non transmis »."""
from banc import *

c = Courtier()
d = Demon(mode="alarmo", courtier=c)
d.pret()
attend(lambda: c.abonne("alarmo/state"), 10)
c.pousse("alarmo/state", "disarmed", retenir=True)
for salve in (1, 5):                        # au moins la réponse d'Alarmo
    t = time.time()
    with c.v:
        c.pousse("openqiara/alarm/set", "ARM_AWAY")
        for i in range(salve):              # finit sur « arming », puis « disarmed » plus bas
            c.pousse("alarmo/state", ["arming", "disarmed"][i % 2])
    bon(f"suivi de {salve} messages : relayé une fois", attend(lambda: c.sur("alarmo/command", t) == ["ARM_AWAY"], 3), c.sur("alarmo/command", t))
    time.sleep(12)
    bon(f"suivi de {salve} messages : la liaison n'est pas tombée", not d.journal("mqtt connection lost", t))
    bon(f"suivi de {salve} messages : aucun avis d'ordre perdu", not c.sur("openqiara/alarm/lost_order", t))
    c.pousse("alarmo/state", "disarmed", retenir=True)
fin()
