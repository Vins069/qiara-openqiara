"""R1-02, D-004 : toute la machine de Home Assistant redémarre, le courtier revient le premier. L'ordre du clavier part,
Alarmo n'est pas encore là : la personne doit être prévenue. Mais jamais à tort quand Alarmo a répondu ou n'a rien à dire."""
import datetime

from banc import *

O, PERDU, HA, ETAT = "alarmo/command", "openqiara/alarm/lost_order", "homeassistant/status", "alarmo/state"
c = Courtier()
d = Demon(mode="alarmo", courtier=c)
d.pret()
attend(lambda: c.abonne(HA) and c.abonne(ETAT), 10)
c.pousse(ETAT, "disarmed", retenir=True)


def ordre(touche, reponse=None, apres=0.0):
    """Ordre du clavier, et la réponse d'Alarmo s'il est là. Rend l'instant et l'avis laissé (None : aucun)."""
    t = time.time()
    d.mcu.envoie(touche)
    attend(lambda: c.sur(O, t), 5)
    if reponse:
        time.sleep(apres)
        c.pousse(ETAT, reponse, retenir=True)
    attend(lambda: c.sur(PERDU, t), 13)
    r = c.sur(PERDU, t)
    return t, json.loads(r[-1]) if r else None


t, a = ordre("kpd 1", "arming", 4)
bon("Alarmo répond en 4 s : aucun avis", a is None, a)
t, a = ordre("kpd 1")
bon("même ordre pendant le délai de sortie : Alarmo se tait, aucun avis", a is None, a)
c.pousse(ETAT, "armed_away", retenir=True)
t, a = ordre("kpd 1")
bon("déjà armée : aucun avis", a is None, a)
c.pousse(HA, "offline")
time.sleep(0.3)
d.coupe_courtier()
d.rend_courtier()
attend(lambda: c.abonne(ETAT), 10)
time.sleep(1)
t, a = ordre("kpd 0")
bon("courtier revenu avant Alarmo : l'ordre sans réponse est signalé", a and a["order"] == "DISARM" and a["count"] == 1, a)
bon("à l'heure où il a été donné", a and abs(datetime.datetime.fromisoformat(a["at"].replace("Z", "+00:00")).timestamp() - t) < 3, a)
bon("avec la raison", a and a.get("reason") == "no_answer", a)
c.pousse(ETAT, "armed_away", retenir=True)
t, a = ordre("kpd 0", "disarmed", 0.5)
bon("Alarmo revenu : l'ordre suivant passe, sans avis", a is None, a)
fin()
