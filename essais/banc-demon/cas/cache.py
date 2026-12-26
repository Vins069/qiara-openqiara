"""G-05 (E1-09) : ordre de cache quand hlcamd manque ou tarde (fbxbusctl en panne, puis lent)."""
from banc import *

c = Courtier()
d = Demon(courtier=c)
d.pret()
d.armer()
E = "openqiara/shutter/state"


def su(etat):
    """Home Assistant et le fichier de réglages connaissent tous deux l'état du cache."""
    return attend(lambda: json.loads(c.retenus.get(E, "{}")).get("state") == etat and bool(d.config().get("shutter_closed")) == (etat == "closed"), 10)


t = c.pousse("openqiara/shutter/set", "close")
bon("hlcamd présent : le cache se ferme", d.mcu.attend(r"^VOLET 02$", t, 5) < 2)
bon("Home Assistant et le fichier de réglages le savent", su("closed"), c.retenus.get(E))
c.pousse("openqiara/shutter/set", "open")
bon("puis il s'ouvre, et c'est su", su("open"), c.retenus.get(E))

open("/tmp/banc/bus.panne", "w").close()
t = c.pousse("openqiara/shutter/set", "close")
bon("hlcamd absent : le cache se ferme quand même", d.mcu.attend(r"^VOLET 02$", t, 5) < 2)
bon("hlcamd absent : la fermeture est enregistrée et publiée", su("closed"), f"Home Assistant : {c.retenus.get(E)}, réglages : {d.config().get('shutter_closed', False)}")
os.remove("/tmp/banc/bus.panne")

with open("/tmp/banc/bus.lent", "w") as f:
    f.write("4")
c.pousse("openqiara/shutter/set", "open")
time.sleep(0.2)
t = c.pousse("openqiara/alarm/set", "DISARM")
r = d.mcu.attend(ARRET, t, 40)
bon("hlcamd lent : l'ordre de désarmement finit par passer", r != JAMAIS, s(r))
bon("hlcamd lent : le désarmement passe en moins d'une seconde", r < 1, s(r))
fin()
