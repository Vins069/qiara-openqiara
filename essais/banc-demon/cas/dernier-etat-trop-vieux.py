"""R3-01 : le fichier du dernier état (Q-05) resté sur la carte : caméra débranchée longtemps, ou passage par la V19, qui
ne le connaît pas. Au-delà de 26 h sans avoir entendu le détecteur, son état n'est plus dit : il ferait sonner Alarmo."""
from banc import *

PORTE, FICHIER = "openqiara/sensor/1/state", "/data/openqiara_avis.json"
c = Courtier()
c.pousse("alarmo/state", "armed_away", retenir=True)
mcu = None
for heures, dite in ((27, False), (1, True)):
    with open(FICHIER, "w") as f:
        json.dump({"states": [{"id": 1, "on": True, "at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - heures * 3600))}]}, f)
    t = time.time()
    d = Demon(mode="alarmo", courtier=c, mcu=mcu)
    mcu = d.mcu
    d.pret()
    attend(lambda: c.sur(PORTE, t), 5)
    recu = [json.loads(v).get("open") for v in c.sur(PORTE, t)]
    bon(f"« ouverte » d'il y a {heures} h : {'dite' if dite else 'jamais dite'} au retour", recu == ([True] if dite else []), c.sur(PORTE, t))
    bon("et le fichier est effacé", attend(lambda: not os.path.exists(FICHIER), 35))
    t = time.time()
    d.mcu.envoie("porte 1")
    bon("le détecteur parle : son état est dit", attend(lambda: c.sur(PORTE, t), 5) and '"open":false' in c.sur(PORTE, t)[0], c.sur(PORTE, t))
    d.arrete()
fin()
