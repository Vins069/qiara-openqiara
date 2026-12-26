"""Q-05 (D-036) : mode Alarmo armé, box éteinte longtemps, caméra relancée entre-temps. Le dernier état entendu de chaque
détecteur survit et se publie au retour ; un mouvement passé, jamais (D-020). Sans coupure, une relance ne publie rien.
Au-delà de 26 h sans avoir entendu le détecteur, son état est oublié (R3-01, dernier-etat-trop-vieux).
Risque accepté par Vincent, montré ici : une porte refermée pendant la relance est d'abord dite « ouverte »."""
from banc import *

PORTE, PIR, FICHIER = "openqiara/sensor/1/state", "openqiara/sensor/2/state", "/data/openqiara_avis.json"


def dits(sujet, champ, depuis):
    return [json.loads(v).get(champ) for v in c.sur(sujet, depuis)]


def relance(pendant=None):
    d.arrete(signal.SIGKILL)
    if pendant:
        d.mcu.envoie(pendant)               # le détecteur parle, personne n'écoute
        time.sleep(0.5)
    n = Demon(mode="alarmo", courtier=c, garder=True, mcu=d.mcu)
    n.pret()
    return n


def garde(id_, on):
    """Le fichier garde cet état du détecteur."""
    try:
        return {"id": id_, "on": on} in [{"id": x["id"], "on": x.get("on", False)} for x in json.load(open(FICHIER)).get("states", [])]
    except (OSError, ValueError):
        return False


def efface(quoi):
    bon(f"{quoi} : une fois dit, le fichier est effacé", attend(lambda: not os.path.exists(FICHIER), 35))


c = Courtier()
d = Demon(mode="alarmo", courtier=c)
d.pret()
c.pousse("alarmo/state", "armed_away", retenir=True)
d.mcu.envoie("porte 1")
d.mcu.envoie("pir 1")
attend(lambda: c.sur(PORTE) and c.sur(PIR), 5)

# 1. la porte s'ouvre pendant la coupure et reste ouverte ; deux relances ; un mouvement passe aussi
t = time.time()
d.coupe_courtier()
d.mcu.envoie("pir 0")
d.mcu.envoie("porte 0")
attend(lambda: garde(1, True), 15)
d = relance()
d = relance()
d.rend_courtier()
attend(lambda: c.sur(PORTE, t), 10)
bon("porte restée ouverte, deux relances : « ouverte » au retour", dits(PORTE, "open", t) and all(dits(PORTE, "open", t)), c.sur(PORTE, t))
bon("le détecteur n'est pas dit perdu", all(dits(PORTE, "reachable", t)))
bon("le mouvement passé n'est pas rejoué", not any(dits(PIR, "motion", t)), c.sur(PIR, t))
efface("porte restée ouverte")

# 2. sans coupure : rien n'est publié à la place du détecteur
t = time.time()
d = relance("porte 1")
time.sleep(3)
bon("relance sans coupure : rien n'est publié sur la porte, aucun fichier", not c.sur(PORTE, t) and not os.path.exists(FICHIER), c.sur(PORTE, t))
t = time.time()
d.mcu.envoie("porte 1")
attend(lambda: c.sur(PORTE, t), 5)

# 3. refermée après la relance, avant le retour : le détecteur a parlé, son ancien état est oublié
t = time.time()
d.coupe_courtier()
d.mcu.envoie("porte 0")
attend(lambda: garde(1, True), 15)
d = relance()
d.mcu.envoie("porte 1")
time.sleep(0.5)
d.rend_courtier()
attend(lambda: c.sur(PORTE, t), 10)
bon("porte refermée après la relance : « fermée » seulement", dits(PORTE, "open", t) and not any(dits(PORTE, "open", t)), c.sur(PORTE, t))
efface("porte refermée après la relance")

# 4. refermée pendant la relance : le risque accepté, puis le détecteur parle
t = time.time()
d.coupe_courtier()
d.mcu.envoie("porte 0")
attend(lambda: garde(1, True), 15)
d = relance("porte 1")
d.rend_courtier()
attend(lambda: c.sur(PORTE, t), 10)
bon("RISQUE ACCEPTÉ : porte refermée pendant la relance, Alarmo armé reçoit « ouverte »", all(dits(PORTE, "open", t)) and c.sur(PORTE, t), c.sur(PORTE, t))
t = time.time()
d.mcu.envoie("porte 1")
bon("corrigé dès que le détecteur parle", attend(lambda: dits(PORTE, "open", t) == [False], 5), c.sur(PORTE, t))
efface("porte refermée pendant la relance")

# 5. rien n'a changé pendant la coupure, mais le courtier a perdu ses valeurs retenues
t = time.time()
d.mcu.envoie("porte 0")
attend(lambda: c.sur(PORTE, t), 5)
d.coupe_courtier()
bon("coupure sans changement : l'état est gardé en moins de 35 s", attend(lambda: garde(1, True), 35))
d = relance()
t = time.time()
c.retenus.pop(PORTE, None)
d.rend_courtier()
attend(lambda: c.sur(PORTE, t), 10)
bon("courtier qui a tout oublié : la porte ouverte est redite", dits(PORTE, "open", t) and all(dits(PORTE, "open", t)), c.sur(PORTE, t))
fin()
