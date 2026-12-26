# Banc du démon entier

Il lance le **vrai `openqiarad`**, compilé pour ce PC, dans une caméra simulée, et mesure ce qu'une personne constaterait : la sirène sonne-t-elle tout de suite, l'ordre part-il une seule fois, la page dit-elle la vérité ? Aucune caméra, aucun Home Assistant n'est contacté : le réseau est privé et fermé.

## Lancer

Linux, root, `unshare`, `ip`, Go et Python 3.8 ou plus.

```
sudo bash essais/banc-demon/banc-demon.sh                       # tous les cas, environ 4 minutes
sudo bash essais/banc-demon/banc-demon.sh sirene-courtier       # un seul
sudo OQ_DEFAUTS=stricts bash essais/banc-demon/banc-demon.sh    # les défauts connus de la V19 comptent comme des échecs
sudo OPENQIARAD=/chemin/openqiarad OPENQIARAD_AVANT=/chemin/v19 bash essais/banc-demon/banc-demon.sh passage-versions
```

`BANC_VERBEUX=1` montre tout le journal, `BANC_SORTIES=<dossier>` le garde. Pour un programme de la V19 : `CGO_ENABLED=0 go build -ldflags "-X main.version=banc-claude" ./cmd/openqiarad` dans une copie du dépôt à l'étiquette `v19`.

## Les cas

| Cas | Question | Constats |
|---|---|---|
| `sirene-courtier` | la sirène sonne et se tait en moins d'une seconde : sans MQTT, courtier en marche, arrêté, muet | G-01 |
| `alarmo-ordres` | mode Alarmo : aucun ordre donné pendant une coupure ne part ensuite ; la page refuse | G-02 |
| `data-pleine` | `/data` pleine : l'état de l'alarme non gardé est signalé, puis écrit dès qu'il y a de la place | G-21 |
| `alarmo-pas-encore-revenu` | mode Alarmo, courtier revenu avant Alarmo : l'ordre resté sans réponse est signalé, et jamais à tort | D-004, R1-02 |
| `porte-pendant-la-coupure` | mode Alarmo : une porte ouverte puis refermée pendant une coupure n'est pas rejouée, un avis daté la signale | R1-05, D-020 |
| `relance-pendant-la-coupure` | mode Alarmo, programme relancé pendant la coupure (box éteinte longtemps) : les avis arrivent quand même, datés, une seule fois ; une urgence n'est pas rejouée | R1-12, D-020, D-004, Q-01 |
| `home-assistant-redemarre` | mode Alarmo, Home Assistant arrêté mais courtier en marche : l'ordre sans auditeur est signalé | D-004 |
| `ordre-recu-en-mode-alarmo` | un ordre reçu de Home Assistant et relayé à Alarmo au milieu d'une salve ne coupe pas la liaison | G-02 |
| `ordre-wifi-brouille` | mode Alarmo, Wi-Fi muet quelques secondes : l'ordre en échec n'arrive jamais ensuite, Home Assistant est prévenu | G-02, D-004 |
| `mode-alarme-par-la-page` | mode changé par la page sans redémarrage, dans les deux sens : jamais « armée » sans que la sirène sonne | G-03, Q-04 |
| `courtier-absent-au-demarrage` | alarme prête, puis panneau et états annoncés quand le courtier arrive | G-04 (V21) |
| `cache` | ordre de cache quand `hlcamd` manque ou tarde | G-05 |
| `page-durcie` | page attaquée : 128 connexions muettes de l'extérieur, courtier détourné, essais de mot de passe | X-03, X-09, X-10, X-21 |
| `dernier-etat` | mode Alarmo, coupure et relance : le dernier état de chaque détecteur est publié au retour | Q-05 |
| `ipv6` | réglage `network.disable_ipv6`, éteint par défaut | D-014 |
| `video-sans-image` | vidéo figée devant un lecteur : Home Assistant l'apprend après deux minutes, avec le motif ; jamais à tort | D-002, P-02 |
| `video-et-acces` | images H.265 rendues à l'identique par RTSP et par HLS ; vidéo (RTSP et page) et page vues de l'extérieur | X-01, Q-02 |
| `passage-versions` | arrêt brutal, version suivante, retour arrière : alarme et réglages gardés | plan, § 6.4 |

## Lire le résultat

- `ok` : le bon comportement est là. `ECHEC` : à corriger.
- `CONNU <constat>` : défaut de la V19, constaté et pas encore corrigé. Il ne fait pas échouer le banc.
- Le jour où il est corrigé, le banc **échoue exprès** (« semble corrigé ») : le lot qui corrige remplace alors `defaut("G-01", …)` par `bon(…)` dans le cas. Un défaut corrigé ne peut donc pas revenir sans être vu.

## Écrire un cas

Un fichier de plus dans `cas/`, sur le modèle du début de `banc.py`. À disposition : `Courtier` (arrêter, rendre muet, rallumer, publier), `Mcu` (porte, mouvement, clavier, sirène), `Demon` (page, journal, arrêt brutal), `Hlcamd` (flux d'essai, figé ou non), `rtsp()`, et l'adresse extérieure `DEHORS`. `/tmp/banc/bus.panne` et `/tmp/banc/bus.lent` règlent le faux `fbxbusctl`. Chaque cas a sa caméra neuve et 280 secondes au plus.

## Ce que le banc simule

- **Microcontrôleur et radio** : `openqiara/cmd/bancmcu`, avec une porte, un détecteur de mouvement instantané, une sirène et un clavier. La sirène répond à la demande d'état ; elle ne compte pas ses délais et n'écoute pas les détecteurs elle-même, ce que fait la vraie.
- **Courtier MQTT** : un petit courtier en Python (sessions gardées, valeurs retenues, QoS 0 et 1).
- **Réseau** : `ssv0` en 192.168.1.20, et une adresse extérieure.
- **Commandes du constructeur** : `fbxupstartctl`, `fbxbusctl` et `reboot` sont notées, jamais exécutées.
- **Vidéo** : un flux H.265 d'essai de 160×90, diffusé comme le fait `hlcamd`.

## Ce qu'il ne prouve pas

- Rien sur le matériel : radio réelle, sirène réelle, Wi-Fi, vrai `hlcamd`, mémoire et vitesse de la caméra. Les délais mesurés sont ceux d'un PC.
- Le programme essayé est compilé pour PC, sans le code C (HomeKit et AAC) : ce n'est **pas** le fichier livré.
- Pas de vrai Mosquitto, Home Assistant ni Alarmo ; pas de mot de passe MQTT, pas de TLS.
- Le débit de 2,5 Mbit/s et le 1080p ne passent pas ici ; la vidéo de la page (HLS) est comparée à la source comme RTSP, l'affichage par un navigateur ne l'est pas.
- `/usr/bin/hlcamd` n'existe pas : la relance par le gardien n'est pas jouée. QIARA Plus non plus : voir `essais/banc-arm`.
