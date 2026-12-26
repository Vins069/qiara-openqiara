"""D-002, P-02 : « Vidéo sans image » dans Home Assistant. Personne ne regarde : inconnu. Un lecteur voit des images : non.
Vidéo figée devant un lecteur : oui après deux minutes, avec le motif. Cache fermé : inconnu. Jamais de redémarrage."""
from banc import *

ENTITE = "homeassistant/binary_sensor/openqiara_diag_video_no_picture/config"


def releve():
    return json.loads(c.retenus.get("openqiara/diag/state", "{}"))


def etat():
    return releve().get("video_no_picture", "absent")


def lecteur():
    while regarde:
        rtsp(secondes=20)


h = Hlcamd()
c = Courtier()
d = Demon(courtier=c, config={"rtsp": {"enabled": True}})
d.pret()
bon("l'entité est annoncée", attend(lambda: ENTITE in c.retenus, 40))
a = json.loads(c.retenus.get(ENTITE, "{}"))
bon("sous l'identifiant attendu par les alertes", a.get("default_entity_id") == "binary_sensor.openqiara_camera_video_sans_image", a.get("default_entity_id"))
bon("personne ne regarde : inconnu", attend(lambda: etat() is None, 5), etat())
regarde = True
threading.Thread(target=lecteur, daemon=True).start()
bon("un lecteur voit des images : « non », tout de suite", attend(lambda: etat() == "OFF", 15), etat())
h.fige()
t = time.time()
bon("vidéo figée devant lui : « oui »", attend(lambda: etat() == "ON", 160), etat())
r = time.time() - t
bon("après deux minutes, ni avant ni longtemps après", 115 < r < 150, s(r))
bon("avec le motif", "aucune image" in releve().get("video_last_reason", ""), releve().get("video_last_reason"))
c.pousse("openqiara/shutter/set", "close")
bon("cache fermé : inconnu", attend(lambda: etat() is None, 10), etat())
appels = open("/tmp/banc/appels").read()
bon("la caméra n'a pas été redémarrée", "reboot" not in appels)
regarde = False
fin()
