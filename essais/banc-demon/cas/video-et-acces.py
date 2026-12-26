"""Flux H.265 rendu à l'identique, et qui peut le lire (X-01). La source est un flux d'essai, pas la caméra."""
from banc import *

h = Hlcamd()
d = Demon(config={"rtsp": {"enabled": True}})
d.pret()
source = unites(open("/banc/h265.bin", "rb").read())
images = [u for u in source if image(u)]
servi, recu = rtsp(secondes=8)
bon("RTSP servi à la maison, annoncé en H.265", servi)
r = [u for u in recu if image(u)]
bon("au moins 6 secondes d'images reçues", len(r) >= 180, len(r))
debut = images.index(r[0]) if r and r[0] in images else -1
bon("chaque image reçue est celle de la source, dans l'ordre, sans trou", debut >= 0 and all(u == images[(debut + i) % len(images)] for i, u in enumerate(r)))
bon("paramètres VPS, SPS, PPS identiques à la source", {u for u in recu if 32 <= genre(u) <= 34} == {u for u in source if 32 <= genre(u) <= 34})

bon("sans mot de passe, de l'extérieur : page refusée", d.api("GET", "/api/v1/status", depuis=DEHORS)[0] in (0, 403))
bon("sans mot de passe, de l'extérieur : vidéo refusée", not rtsp(DEHORS)[0])
bon("mot de passe posé par la page", d.api("PUT", "/api/v1/config/admin", {"password": "mot-de-passe-du-banc"})[0] == 200)
bon("la page le demande", d.api("GET", "/api/v1/status")[0] == 401 and d.api("GET", "/api/v1/status", motdepasse="mot-de-passe-du-banc")[0] == 200)
servi, recu = rtsp(secondes=8)
r = [u for u in recu if image(u)]
debut = images.index(r[0]) if r and r[0] in images else -1
bon("avec mot de passe, de la maison : vidéo servie, mêmes images que la source, sans trou", servi and len(r) >= 180 and debut >= 0
    and all(u == images[(debut + i) % len(images)] for i, u in enumerate(r)), len(r))
bon("avec mot de passe, de l'extérieur : vidéo refusée", not rtsp(DEHORS)[0])
M = {"motdepasse": "mot-de-passe-du-banc"}
code, r = d.api("GET", "/stream/HLS_TEST.m3u8", **M)
bon("vidéo de la page, de la maison : servie", code == 200 and "#EXTM3U" in str(r), code)
parametres, recu, vus = hls(10, "mot-de-passe-du-banc")
r = [u for u in recu if image(u)]
debut = images.index(r[0]) if r and r[0] in images else -1
bon("HLS : au moins 6 secondes d'images, segments à la suite", len(r) >= 180 and vus == list(range(vus[0], vus[0] + len(vus))), f"{len(r)} images, {len(vus)} segments")
bon("HLS : chaque image reçue est celle de la source, dans l'ordre, sans trou", debut >= 0 and all(u == images[(debut + i) % len(images)] for i, u in enumerate(r)))
bon("HLS : VPS, SPS, PPS annoncés identiques à la source", set(parametres) == {u for u in source if 32 <= genre(u) <= 34}, len(parametres))
bon("vidéo de la page, de l'extérieur avec le bon mot de passe : refusée", d.api("GET", "/stream/HLS_TEST.m3u8", depuis=DEHORS, **M)[0] == 403)
bon("et le reste de la page y répond toujours", d.api("GET", "/api/v1/status", depuis=DEHORS, **M)[0] == 200)
fin()
