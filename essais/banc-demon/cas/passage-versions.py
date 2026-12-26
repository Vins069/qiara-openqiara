"""Arrêt, relance, changement de version et retour arrière : l'alarme reste armée, les réglages restent lus.
OPENQIARAD_AVANT=<programme de la V19 pour PC> : vrai passage V19 -> version essayée -> V19 ; sinon, simple relance."""
from banc import *

c = Courtier()
m = Mcu()
d = Demon(courtier=c, mcu=m, binaire="/banc/openqiarad-avant", config={"alarm": {"mode": "standalone", "pending_delay_seconds": 5}})
d.pret()
d.armer()
avant = d.config()
for nom, prog in [("version essayée", "/banc/openqiarad"), ("retour à la version d'avant", "/banc/openqiarad-avant")]:
    d.arrete(signal.SIGKILL)               # comme une coupure de courant
    d = Demon(courtier=c, mcu=m, garder=True, binaire=prog)
    d.pret()
    bon(f"{nom} : l'alarme est toujours armée", d.alarme() == "armed_away", d.alarme())
    bon(f"{nom} : Home Assistant la voit armée", attend(lambda: c.retenus.get("openqiara/alarm/state") == "armed_away", 5))
    apres = d.config()
    bon(f"{nom} : capteurs, codes, vidéo et alarme inchangés dans les réglages", all(apres.get(k) == avant.get(k) for k in ("sensors", "video", "alarm", "mqtt")))
t = m.envoie("porte 0")
r = m.attend(ENTREE, t, 5)
bon("porte ouverte : délai d'entrée demandé à la sirène", r < 1, s(r))
r = m.attend(ALERTE, t, 15)
# le programme compte 5 s de plus que la sirène (sirenMargin) : ici elle reste muette, c'est lui qui déclenche
bon("sirène muette : alerte donnée par le programme, 5 s réglées + 5 s de marge", 9 < r < 12, s(r))
fin()
