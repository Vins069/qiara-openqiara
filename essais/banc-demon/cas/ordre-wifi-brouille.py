"""D-004 : le Wi-Fi se tait quelques secondes, sans que la liaison tombe. Un ordre pour Alarmo déclaré en échec ne doit
pas arriver quand le Wi-Fi revient : le noyau de la caméra, lui, réessaie de l'envoyer. Home Assistant est prévenu."""
from banc import *

O, PERDU, HA = "alarmo/command", "openqiara/alarm/lost_order", "198.51.100.7"


def route(genre):
    """local : l'adresse de Home Assistant répond ; blackhole : tout ce qui lui est envoyé se perd en route."""
    subprocess.run(["ip", "route", "replace", genre, HA, "table", "local"] + (["dev", "lo"] if genre == "local" else []), check=True)


route("local")
c = Courtier(hote=HA)
d = Demon(mode="alarmo", courtier=c)
d.pret()
attend(lambda: c.abonne("alarmo/state"), 10)
for silence in (7, 12):
    t = time.time()
    route("blackhole")
    d.mcu.envoie("kpd 0")
    bon(f"silence de {silence} s : l'échec est au journal", attend(lambda: d.journal("alarmo command publish failed", t), 8))
    time.sleep(max(0, t + silence - time.time()))
    route("local")
    time.sleep(12)                          # le noyau espace ses essais : de quoi le laisser livrer
    bon(f"silence de {silence} s : l'ordre en échec n'arrive jamais", not c.sur(O, t), c.sur(O, t))
    r = attend(lambda: c.sur(PERDU, t), 40)
    bon(f"silence de {silence} s : au retour, Home Assistant sait qu'un DISARM n'est pas passé",
        r and json.loads(c.sur(PERDU, t)[-1])["order"] == "DISARM", c.sur(PERDU, t))
t = time.time()
d.mcu.envoie("kpd 1")
bon("l'ordre suivant passe", attend(lambda: c.sur(O, t) == ["ARM_AWAY"], 10), c.sur(O, t))
fin()
