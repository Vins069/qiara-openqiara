"""G-03 : passer d'Alarmo à l'alarme intégrée par la page. La caméra ne doit jamais se dire armée sans l'être."""
from banc import *

d = Demon(mode="alarmo", broker="tcp://127.0.0.1:1")
d.pret()
bon("mode changé par la page", d.api("PUT", "/api/v1/config/alarm", {"mode": "standalone"})[0] == 200)
code, r = d.armer()
t = d.mcu.envoie("pir 0")
sonne = d.mcu.attend(ALERTE, t, 8) != JAMAIS
bon("armement refusé, ou alarme qui sonne vraiment", code >= 400 or sonne, f"code {code}, page « {d.alarme()} », sirène : {'oui' if sonne else 'non'}")
bon("et le journal dit que l'ordre n'a rien armé", d.journal("alarm order ignored"))
d.arrete()

# Q-04 : dans l'autre sens. La maison est armée par l'alarme intégrée, la page passe à Alarmo, rien n'est redémarré :
# l'alarme en service reste l'intégrée, et elle doit sonner, puis se taire au code.
c = Courtier()
d = Demon(courtier=c, mcu=d.mcu)
d.pret()
d.armer()
bon("alarme intégrée armée", d.alarme() == "armed_away", d.alarme())
bon("mode passé à Alarmo par la page", d.api("PUT", "/api/v1/config/alarm", {"mode": "alarmo"})[0] == 200)
bon("la page demande un redémarrage", d.api("GET", "/api/v1/alarm")[1].get("restart_required") is True)
c.pousse("alarmo/state", "disarmed", retenir=True)
time.sleep(0.5)
bon("Alarmo, pas encore en service, ne change pas l'alarme", d.alarme() == "armed_away", d.alarme())
t = d.mcu.envoie("pir 0")
r = d.mcu.attend(ALERTE, t, 8)
bon("mouvement : la sirène sonne en moins d'une seconde", r < 1, s(r))
bon("et la page dit que l'alarme sonne", attend(lambda: d.alarme() == "triggered", 3), d.alarme())
t = d.mcu.envoie("kpd 0")
r = d.mcu.attend(ARRET, t, 8)
bon("le code au clavier la fait taire en moins d'une seconde", r < 1, s(r))
bon("et la maison est désarmée", attend(lambda: d.alarme() == "disarmed", 3), d.alarme())
bon("aucun ordre n'est parti chez Alarmo", not c.sur("alarmo/command"), c.sur("alarmo/command"))
d.arrete()
d = Demon(courtier=c, garder=True, mcu=d.mcu)
d.pret()
attend(lambda: c.abonne("alarmo/state"), 10)
t = time.time()
d.mcu.envoie("kpd 1")
bon("après redémarrage, Alarmo est en service", attend(lambda: c.sur("alarmo/command", t) == ["ARM_AWAY"], 5), c.sur("alarmo/command", t))
d.arrete()

# R3-02 : Alarmo est en service et armé, la page passe à l'alarme intégrée, rien n'est redémarré : Alarmo commande
# toujours la maison. La page le dit, refuse d'armer et sait désarmer.
c.pousse("alarmo/state", "armed_away", retenir=True)
d = Demon(mode="alarmo", courtier=c, mcu=d.mcu)
d.pret()
bon("Alarmo armé, dit par la page", attend(lambda: d.alarme() == "armed_away", 5), d.alarme())
bon("mode passé à l'alarme intégrée", d.api("PUT", "/api/v1/config/alarm", {"mode": "standalone"})[0] == 200)
r = d.api("GET", "/api/v1/alarm")[1]
bon("la page dit toujours « armée », et demande un redémarrage", r.get("state") == "armed_away" and r.get("restart_required") is True, r)
t = time.time()
bon("armer par la page est refusé", d.armer("arm_night")[0] == 409 and not c.sur("alarmo/command", t), c.sur("alarmo/command", t))
code, r = d.armer("disarm")
bon("désarmer par la page parvient à Alarmo", code == 200 and c.sur("alarmo/command", t) == ["DISARM"], f"code {code} {r}, {c.sur('alarmo/command', t)}")
fin()
