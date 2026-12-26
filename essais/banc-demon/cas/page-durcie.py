"""X-09, X-03, X-10, X-21 : la page du démon entier, attaquée de l'extérieur et de la maison."""
from banc import *


def muettes(n):
    out = []
    for _ in range(n):
        k = socket.socket()
        k.bind((DEHORS, 0))
        k.settimeout(3)
        try:
            k.connect((MAISON, WEB))
            out.append(k)
        except OSError:
            k.close()
    time.sleep(0.3)
    return out


def chrono(**a):
    t = time.time()
    code = d.api("GET", "/api/v1/status", **a)[0]
    return code, time.time() - t


c = Courtier()
d = Demon(courtier=c)
d.pret()
ks = muettes(128)
code, t = chrono()
bon("128 connexions muettes de l'extérieur, sans mot de passe : la page répond aussitôt à la maison", code == 200 and t < 2, f"{t:.1f} s")
for k in ks:
    k.close()
bon("adresse extérieure : coupée sans réponse", d.api("GET", "/api/v1/status", depuis=DEHORS)[0] == 0)

d.api("PUT", "/api/v1/config/mqtt", {"broker": "tcp://127.0.0.1:1883", "password": "compte-du-banc"})
code, r = d.api("PUT", "/api/v1/config/mqtt", {"broker": "tcp://192.168.1.66:1883"})
bon("courtier détourné sans retaper le mot de passe : refusé", code == 400 and "192.168.1.66" not in json.dumps(d.config()["mqtt"]), code)
bon("et la tentative est au journal, avec sa provenance", attend(lambda: d.journal("mqtt broker change refused.*depuis="), 5))

M = "mot-de-passe-du-banc"
bon("mot de passe posé", d.api("PUT", "/api/v1/config/admin", {"password": M})[0] == 200)
ks = muettes(128)
code, t = chrono(motdepasse=M)
bon("128 connexions muettes de l'extérieur, avec mot de passe : la page répond aussitôt à la maison", code == 200 and t < 2, f"{t:.1f} s")
for k in ks:
    k.close()
t = time.time()
codes = {d.api("GET", "/api/v1/status", motdepasse=M)[0] for _ in range(60)}
bon("60 requêtes avec le bon mot de passe en moins de 2 s", codes == {200} and time.time() - t < 2, f"{time.time() - t:.1f} s")
t = time.time()
codes = {d.api("GET", "/api/v1/status", depuis=DEHORS, motdepasse=f"faux-{i}")[0] for i in range(8)}
bon("8 essais faux de l'extérieur : tous refusés, et freinés", codes == {401} and time.time() - t >= 3, f"{time.time() - t:.1f} s")
bon("le propriétaire entre toujours, d'ici et de dehors", chrono(motdepasse=M)[0] == 200 and chrono(motdepasse=M, depuis=DEHORS)[0] == 200)
bon("la sirène sonne pendant ce temps", d.api("POST", "/api/v1/commands/alarm", {"action": "arm_away"}, motdepasse=M)[0] == 200
    and d.mcu.attend(ALERTE, d.mcu.envoie("pir 0"), 10) < 1.5)
fin()
