# Politique de sécurité

OpenQiara est un projet **alpha** maintenu par une seule personne sur son
temps libre. Le périmètre de sécurité visé est aujourd'hui **un LAN de
confiance**, pas une exposition Internet.

## Modèle de menace

Ce qui est considéré _hors périmètre_ aujourd'hui :

- Exposition de la caméra sur Internet (port-forwarding, reverse proxy
  public, etc.). **Ne fais pas ça.** Les protections actuelles ne sont
  pas suffisantes pour un attaquant non-LAN.
- Attaque depuis un autre appareil malveillant déjà présent sur le même
  réseau Wi-Fi. La caméra accepte des commandes via MQTT, HomeKit et son
  API HTTP locale ; sans mot de passe, ou avec un compte du courtier MQTT, un
  tel appareil peut piloter l'alarme.

Le trafic MQTT peut être **chiffré (TLS/mTLS)** contre l'écoute et
l'usurpation sur le LAN : utiliser un schéma de broker `ssl://` et les
options `tls_*`. Configuration par fichier uniquement — voir
[`docs/mqtt.md`](docs/mqtt.md) § « TLS / mTLS ».

Ce qui est considéré _dans périmètre_ :

- Les credentials du repo (clés vendor, etc.) — il n'y en a aucun par
  conception.
- L'intégrité du firmware constructeur sous-jacent — `openqiarad` est un
  overlay, il ne re-flashe pas le firmware MCU.
- La récupération en cas de bricolage utilisateur (backups SD documentés
  dans le README).

## Limitations sécurité connues

- Le flux RTSP n'a pas de mot de passe. Depuis OpenQIARA Claude V20, la vidéo,
  en RTSP comme dans la page, est réservée à la maison (ou à un VPN), sauf
  réglage `rtsp.allow_remote`, qui ouvre les deux (la page garde son mot de passe).
- La page est en HTTP : le mot de passe circule en clair sur le réseau.
- Sans mot de passe, tout appareil de la maison pilote la caméra.
- Tout compte du courtier MQTT peut commander la caméra, y compris désarmer
  sans code (voir [`docs/mqtt.md`](docs/mqtt.md) § « Droits du courtier »).
- Le script de démarrage ouvre tous les ports, et la caméra ne filtre rien en
  IPv6. Un réglage, éteint par défaut, coupe l'IPv6 du Wi-Fi ; il est sans
  effet si HomeKit est activé et n'a pas encore été essayé sur une caméra (voir
  [`docs/install.md`](docs/install.md)).
- Les endpoints `/api/v1/commands/debug/pkt` et
  `/api/v1/commands/debug/siren/sequence`, activables via `-debug`, peuvent
  bloquer le microcontrôleur.

## Signaler une vulnérabilité

Pour la distribution OpenQIARA Claude et ce qu'elle ajoute, suivre le
[`SECURITY.md`](../SECURITY.md) à la racine. Pour le projet d'origine
OpenQiara : [Security Advisories de l'amont](https://github.com/Caligone/openqiara/security/advisories/new).

## Pas de support garanti

Projet personnel : aucun délai de réponse n'est promis. Une correction sort
dans la version suivante.
