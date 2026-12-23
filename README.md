# OpenQIARA Claude V18 et QIARA Plus v10

Distribution prête à l'emploi d'[OpenQiara](https://github.com/Caligone/openqiara) pour les caméras **Qiara**, le modèle rond à cache (« HOMELABCAM »). Elle remet la caméra et ses capteurs 868 MHz en service **en local, dans Home Assistant**, sans le cloud Qiara, arrêté depuis octobre 2025.

**Télécharger** : [paquet/OpenQIARA-Claude-V18.zip](paquet/OpenQIARA-Claude-V18.zip). Son empreinte SHA-256 est dans [paquet/OpenQIARA-Claude-V18.zip.sha256](paquet/OpenQIARA-Claude-V18.zip.sha256). La [dernière release](../../releases/latest) porte la version signée pour la mise à jour automatique (`update.json`, `update.json.sig`, `openqiarad-claude-v18`) et l'outil `oqsign`.

## Qu'est-ce que c'est ?

Le kit Qiara comprend une caméra, des détecteurs d'ouverture et de mouvement, une sirène et un clavier. La caméra sert aussi de centrale radio pour les capteurs. Quand le cloud s'est arrêté, l'application et l'alarme ont cessé de fonctionner.

[OpenQiara](https://github.com/Caligone/openqiara), écrit par Caligone, remplace la partie cloud par un petit programme qui tourne directement sur la caméra. Il pilote la radio des capteurs, fait tourner l'alarme et publie tout dans Home Assistant par MQTT.

**OpenQIARA Claude V18** reprend OpenQiara v0.1.0-rc.23 et y ajoute la vidéo H.265, les réglages d'image, la santé de la caméra, une installation sans édition à la main et, depuis la V17, la mise à jour automatique signée. **QIARA Plus v10** est une couche de fiabilité installée à côté : elle relance ce qui se bloque et permet de revenir en arrière après une mise à jour ratée.

```
 Capteurs 868 MHz ──radio──► Caméra Qiara ──MQTT──► Home Assistant (+ Alarmo)
 (ouverture, mouvement,      OpenQIARA Claude V18
  sirène, clavier)           QIARA Plus v10       ──RTSP──► Frigate, go2rtc, lecteur vidéo
```

Rien ne sort de votre réseau : ni image, ni donnée de capteur. La seule connexion voulue vers Internet est la lecture, toutes les 12 heures, de la dernière version signée publiée sur GitHub (mise à jour automatique, coupable à tout moment).

## Nouveau dans la V18

La vidéo ne change pas : H.265, débit et réglages d'image sont ceux de la V17. Plusieurs de ces points viennent des versions rc.28 à rc.35 d'OpenQiara, le projet de Caligone.

### Sécurité

- **Autres sites refusés** : une page web ouverte dans un navigateur de la maison ne peut plus envoyer d'ordre à la caméra (désarmement, codes du clavier), ni lire ses réponses. Les scripts, Home Assistant et l'interface de la caméra ne changent pas (reprise de la rc.35).
- **Failles connues** : construction avec Go 1.26.12 et bibliothèques à jour. `govulncheck` en trouvait 7 dans la V17, il en reste 1 : elle concerne la bibliothèque utilisée par HomeKit et n'a pas de correctif publié.

### Alarme et capteurs

- **Capteur muet = « indisponible »** dans Home Assistant : le détecteur et les entités de pile suivent la liaison radio (30 minutes de silence pour la sirène, 26 heures pour les autres). Une automatisation peut donc prévenir d'une pile morte (reprise adaptée de la rc.30).
- **La sirène reste toujours commandable** : Home Assistant n'envoie aucun ordre à une entité indisponible. Une sirène crue muette à tort reçoit donc quand même l'ordre de sonner.
- **« Pile faible » de la sirène** : nouvelle entité, vraie à 20 % ou moins (rc.30).
- **Sirène muette** : la caméra l'interroge au lieu de redémarrer pour rien (rc.28).

Avec Alarmo, un capteur indisponible est ignoré, sauf si l'option « Trigger when unavailable » de ce capteur est cochée (décochée par défaut).

### Démarrage

- **La vidéo attend le Wi-Fi** jusqu'à 2 minutes, en arrière-plan, sans retarder la radio de l'alarme (rc.29). Ce point est dans `boot.sh` : il concerne les installations neuves et les mises à niveau par SSH, pas la mise à jour automatique.

### Passer de la V17 à la V18

Une caméra sous V17 l'installe d'elle-même à la vérification suivante (toutes les 12 heures), alarme désarmée, si la mise à jour signée est active. À la main : mise à niveau SSH (étape 5b).

## Nouveau dans la V17

### Mise à jour automatique signée

La caméra se met à jour d'elle-même depuis le dépôt `Vins069/qiara-openqiara`, **uniquement avec une version signée par son propriétaire**. L'installation passe par QIARA Plus : la nouvelle version est mise à l'essai, validée par la santé de la caméra, ou la précédente revient toute seule.

- **Active dès l'installation de la V17**, avec une vérification toutes les 12 heures. Elle se coupe à tout moment (`PUT /api/v1/update/signed` avec `{"enabled":false}`).
- **Jamais alarme armée** : aucune installation ni redémarrage tant que l'alarme n'est pas désarmée et son état connu.
- **Contrôle du flux vidéo.** La caméra ne relance pas son application si la vidéo ne coule pas déjà. Après la relance, la nouvelle version vérifie elle-même que la vidéo revient ; sinon la version précédente est remise automatiquement. Cache de l'objectif fermé, le flux est en pause par conception : rien n'est contrôlé.
- **Signature Ed25519** : une release non signée ou signée par une autre clé est ignorée. Une version ne peut ni être rejouée ni ramener la caméra en arrière. La clé privée reste chez son propriétaire ; la caméra ne connaît que la clé publique.
- **État dans Home Assistant** : entités « Mise à jour signée », « Version signée en service », « Dernière version signée vue », « Dernière vérification ». Le paquet `openqiara_claude_v17_mise_a_jour_signee.yaml` envoie une notification à l'essai, à l'installation, au retour arrière et en cas de refus.
- **Outil `oqsign`** (poste du propriétaire) : création de la paire de clés, signature d'une version, vérification.

Détails, procédure de clé et publication d'une version : [openqiara/docs/mise-a-jour-signee.md](openqiara/docs/mise-a-jour-signee.md).

### Corrections de bugs

- **Détecteur de mouvement à la sortie** : un détecteur de mouvement n'est plus retenu « en alarme » à la fin du délai de sortie. Sa fin de mouvement ne ferme qu'une fenêtre du micrologiciel (environ 20 s), que le passage de la personne qui part ouvre toujours pendant le délai de sortie : l'alarme pouvait donc se déclencher à la fin du délai. Seules les ouvertures encore ouvertes déclenchent (reprise de la correction de la rc.25 d'OpenQiara).
- **Compilateur** : la V16 était construite avec Go 1.26.1, dont la bibliothèque standard a 29 failles connues (dont `crypto/x509`, `crypto/tls`, `net/http`). La V17 est construite avec Go 1.26.11 : le contrôle `govulncheck` ne trouve plus aucune faille de la bibliothèque standard.

### Améliorations

- **Mise à jour automatique livrée** : la V16 l'annonçait sans la fournir ; elle est livrée et activée (voir ci-dessus).
- **Revue indépendante du code avant livraison** : un dépôt en échec qui a posé l'essai l'annule ; un manifeste bien signé mais invalide est classé « Version refusée » et non « Signature refusée » ; rien n'est écrit sur la carte tant que la fonction est coupée ; l'ordre de relance est suivi jusqu'au bout ; une version quittée à la main n'est pas réinstallée.
- **Construction reproductible vérifiée** : Go 1.26.11 et zig 0.17.0 sont contrôlés par `build-arm.sh`, qui refuse toute autre version, car la somme du binaire en dépend.
- **Essais** : ajout de tests pour la mise à jour signée, le contrôle du flux, l'outil `oqsign` et la clé de publication (voir « État des essais »).

### Mettre la V16 à niveau

Une caméra sous V16 passe à la V17 par la mise à niveau SSH (étape 5b). C'est la **dernière fois** qu'elle se fait à la main : les versions suivantes, signées, arrivent d'elles-mêmes. Le contrôle du flux vidéo après la relance protège les mises à jour **vers** la V17 et les suivantes, pas cette première installation.

> **Autre dépôt, autre clé.** La clé publique gravée dans le binaire est celle de l'auteur : une caméra ne suit que les versions signées par lui. Pour publier vos propres versions, gravez votre clé (`openqiara/internal/sigupdate/keys.go`), reconstruisez et réglez `signed_update.repo`.

## Nouveau dans la V16

- **Base OpenQiara v0.1.0-rc.23** (31/10/2026) : plusieurs codes pour le clavier, état « inconnu » d'un capteur qui n'a pas encore parlé depuis le démarrage, correctifs du projet. Le dépôt d'origine reçoit en retour les améliorations de cette distribution, une par une ([PR #72](https://github.com/Caligone/openqiara/pull/72) : écriture atomique de l'état de l'alarme).
- **Mises à jour de la distribution** par `mettre-a-niveau.sh`, avec l'essai et le retour arrière automatique de QIARA Plus. Une mise à jour automatique depuis ce dépôt, signée, est livrée dans la V17 (voir ci-dessus).
- **Codec fixé par la configuration** : plus de bascule de codec en cours de flux ni de sonde au démarrage (règle du projet OpenQiara, voir le ticket #64). Si hlcamd produit un autre codec que le réglage, rien n'est servi, l'entité « Codec vidéo différent du réglage » passe à ON et le paquet Home Assistant prévient.
- **Correction d'un arrêt possible d'OpenQiara** à la reconnexion MQTT, quand un capteur envoyait sa température au même instant (défaut présent depuis plusieurs versions).
- **Paquet Home Assistant** : 8 automatisations, dont deux nouvelles : aucune image servie (codec), et détecteur de mouvement remis à zéro après un redémarrage de la caméra.
- Une caméra sous V15 passait à la V16 par la mise à niveau SSH : capteurs, réglages et QIARA Plus sont conservés (de même pour la V17).

## Ce que la distribution apporte

- **Vidéo H.265** : la moitié du débit à qualité égale. Débit et intervalle d'image clé sont réglables ; H.264 reste possible. Le codec servi est toujours celui de la configuration.
- **Réglages d'image** de l'ancienne application Qiara, pilotables depuis Home Assistant : luminosité, contraste, saturation, clarté, vision de nuit (automatique, forcée, coupée), rotation, réglages de nuit.
- **Santé de la caméra** dans Home Assistant : Wi-Fi, mémoire, carte SD, température, processeur, version, codec.
- **Qualité de l'air** mesurée par la caméra : composés organiques volatils, CO₂ équivalent, indice de 1 à 5.
- **Meilleure tenue aux coupures** :
  - l'état de l'alarme survit à une coupure de courant ;
  - le flux vidéo reprend proprement après une perte ;
  - une commande ancienne n'est pas rejouée au démarrage.
- **QIARA Plus** :
  - lanceur à quatre emplacements (usine, précédent, bon, nouveau) ;
  - surveillant ;
  - mise à jour avec période d'essai et retour arrière automatique ;
  - boîte noire avant redémarrage ;
  - SSH de secours en option.
- **Installation guidée** : un seul fichier de configuration, puis un outil pour Linux, macOS ou Windows. L'appairage des capteurs est conservé, comme les fichiers du constructeur, dont la licence de la détection de personnes.
- **Services du cloud Qiara neutralisés** à la source, avec retour possible.

## Avant de commencer

| Il faut | Détail |
|---|---|
| La caméra Qiara | Avec sa carte microSD d'origine, et ses capteurs déjà appairés |
| Un Wi-Fi 2,4 GHz | Mot de passe WPA2 ; la caméra ne connaît pas le 5 GHz |
| Home Assistant | Avec un courtier MQTT (par exemple le module Mosquitto) et un compte pour la caméra |
| Une clé SSH | Créée en une commande, voir l'étape 3 |
| Linux | Le paquet `e2fsprogs`, en général déjà installé |
| macOS | `brew install e2fsprogs` |
| Windows 11 (ou 10 22H2) | WSL avec Ubuntu, usbipd-win et un **lecteur de carte USB** (voir l'étape 5a) |

## Tutoriel

Comptez 30 minutes, dont 10 à 15 où la caméra travaille seule.

### Étape 1 : télécharger et vérifier le paquet

1. Téléchargez [OpenQIARA-Claude-V18.zip](paquet/OpenQIARA-Claude-V18.zip) et [son fichier .sha256](paquet/OpenQIARA-Claude-V18.zip.sha256) dans le même dossier.
2. Vérifiez que le fichier n'a pas été abîmé. La commande doit répondre « OK », ou afficher la même empreinte que le fichier `.sha256` :
   - Linux : `sha256sum -c OpenQIARA-Claude-V18.zip.sha256`
   - macOS : `shasum -a 256 -c OpenQIARA-Claude-V18.zip.sha256`
   - Windows (PowerShell) : `Get-FileHash .\OpenQIARA-Claude-V18.zip -Algorithm SHA256`
3. Décompressez le zip. Vous obtenez un dossier `OpenQIARA-Claude-V18` : toutes les commandes suivantes se lancent depuis ce dossier.

### Étape 2 : préparer Home Assistant

1. Installez un courtier MQTT s'il n'y en a pas : Paramètres, Modules complémentaires, **Mosquitto broker**, Installer, puis Démarrer.
2. Créez un compte pour la caméra. Avec Mosquitto, un utilisateur Home Assistant dédié suffit, par exemple `camera-qiara`, avec son propre mot de passe.
3. Vérifiez que l'intégration **MQTT** est configurée (Paramètres, Appareils et services).
4. Notez l'adresse IP de Home Assistant, par exemple `192.168.1.10`.

### Étape 3 : créer une clé SSH

La clé permet à l'outil, puis à vous, de se connecter à la caméra sans mot de passe.

```
ssh-keygen -t ed25519
```

La même commande marche sous Linux, macOS et Windows (PowerShell). Acceptez l'emplacement proposé. Elle crée deux fichiers ; seul `id_ed25519.pub` (la clé publique) est copié sur la caméra.

> Mise à niveau depuis Windows : laissez la phrase secrète vide, car l'outil travaille sans interaction. Sous Linux et macOS, une clé protégée fonctionne si elle est chargée par `ssh-add`.

### Étape 4 : remplir `configuration.txt`

Ouvrez `configuration.txt` avec un éditeur de texte. Une ligne par réglage, sous la forme `NOM=valeur`, sans guillemets.

| Réglage | À remplir | Exemple |
|---|---|---|
| `WIFI_SSID`, `WIFI_MOT_DE_PASSE` | Pour la carte SD | `MaBox`, `motdepasse` |
| `CLE_SSH_PUBLIQUE` | Toujours | `~/.ssh/id_ed25519.pub` (valeur proposée) |
| `MQTT_SERVEUR` | Toujours, l'adresse seule | `192.168.1.10` |
| `MQTT_UTILISATEUR`, `MQTT_MOT_DE_PASSE` | Toujours | le compte de l'étape 2 |
| `CAMERA_ADRESSE` | Pour la mise à niveau par SSH | `192.168.1.50` |

Les autres réglages ont des valeurs par défaut éprouvées sur une caméra réelle :

| Réglage | Défaut | Signification |
|---|---|---|
| `CODEC` | `h265` | `h264` si vous utilisez HomeKit |
| `DEBIT` | `2500000` | 2,5 Mbit/s en 1080p (de 500 000 à 8 000 000) |
| `IMAGE_CLE` | `1` | une image clé par seconde ; `2` pour une toutes les 0,5 s |
| `DETECTION_INTERNE` | `oui` | `non` si Frigate fait la détection |
| `REGLAGES_IMAGE` | `deverrouilles` | modifiables depuis Home Assistant, ou `verrouilles` |
| `QIARA_PLUS` | `oui` | recommandé |
| `SERVICES_CLOUD` | `neutraliser` | ou `laisser` |
| `SSH_SECOURS_PORT` | `0` | second accès SSH de secours, par exemple `2222` |
| `HOMEKIT` | `non` | `oui` exige `CODEC=h264` |

> **Le nom du Wi-Fi doit être exact** : majuscules, espaces et tirets comptent. L'outil de l'étape 5a le compare aux réseaux captés par l'ordinateur et signale un écart. Sous Windows 11, ce contrôle demande que la localisation soit activée ; sous macOS, il n'est pas disponible. Dans tous les cas, l'installation reste possible.

Ce fichier contient vos mots de passe : ne le partagez pas, et effacez-le après l'installation.

### Étape 5a : caméra jamais modifiée, préparer la carte SD

1. Éteignez la caméra, retirez la carte microSD et mettez-la dans l'ordinateur.
2. Lancez l'outil de votre système :
   - **Linux** : repérez la carte avec `lsblk`. Elle a trois partitions et fait environ 4 Go. Lancez ensuite `sudo bash preparer-carte-sd.sh --disque sdX`, en remplaçant `sdX` par son nom.
   - **macOS** : repérez la carte avec `diskutil list`, puis `sudo bash preparer-carte-sd.sh --disque diskN`.
   - **Windows** : Windows ne sait pas écrire les partitions Linux de la carte. Le lecteur est donc confié à WSL le temps de l'opération. Une seule fois :
     1. installez WSL : `wsl --install -d Ubuntu`, redémarrez, ouvrez Ubuntu pour créer le compte, puis `wsl --update` ;
     2. installez usbipd-win : `winget install --exact dorssel.usbipd-win`.

     Ensuite, ouvrez PowerShell **en tant qu'administrateur** dans le dossier du paquet, puis :

     ```
     powershell -ExecutionPolicy Bypass -File .\Preparer-carte-SD.ps1
     ```

     L'outil affiche les périphériques USB et demande le numéro (BUSID) du lecteur de carte, en général « Périphérique de stockage de masse USB ». Les lecteurs intégrés à certains portables (PCIe ou Realtek) ne passent pas dans WSL : prenez alors un lecteur USB externe.
3. L'outil commence par reconnaître la carte et refuse tout disque qui n'est pas celui d'une Qiara. Il demande ensuite confirmation, puis :
   - il sauvegarde `/data` dans `sauvegarde-carte-<date>/` ;
   - il reformate `/data` en reprenant l'appairage des capteurs et les fichiers du constructeur ;
   - il ajoute le dossier `/media/oqc` ;
   - il relit tout ce qu'il a écrit.

   Le reste de la carte n'est pas touché. Pour un essai à blanc, ajoutez `--essai` (`-Essai` sous Windows) : tout est contrôlé, rien n'est écrit.
4. Remettez la carte dans la caméra et branchez-la. Le premier démarrage prend environ 2 minutes. L'installation se termine ensuite seule, avec un redémarrage : **10 à 15 minutes en tout**. Ne débranchez pas la caméra pendant ce temps ; une coupure est reprise, mais elle rallonge l'installation.

### Étape 5b : caméra déjà sous OpenQiara, mise à niveau par SSH

Remplissez `CAMERA_ADRESSE`, puis lancez :

- **Linux et macOS** : `bash mettre-a-niveau.sh`
- **Windows** : `powershell -ExecutionPolicy Bypass -File .\Mettre-a-niveau.ps1` (WSL est nécessaire, usbipd-win non)

L'outil se déroule ainsi :

1. il contrôle la caméra sans rien modifier ;
2. il sauvegarde `openqiara.json`, `boot.sh` et `post_boot.sh` dans `sauvegarde-camera-<date>/` ;
3. il envoie le paquet en vérifiant les empreintes ;
4. il suit l'installation et affiche le rapport à la fin.

Les capteurs, la configuration MQTT et vos réglages sont gardés. Un codec ou un débit déjà choisi sur la caméra n'est pas remplacé. HomeKit actif et H.265 sont incompatibles : l'outil refuse alors et explique pourquoi.

### Étape 6 : vérifier l'installation

```
ssh root@<adresse de la caméra> sh /media/oqc/installer.sh etat
```

Le rapport indique si l'installation a réussi, si la liaison MQTT est établie et si la version complète est validée. L'adresse de la caméra se trouve dans la liste des appareils de votre box.

### Étape 7 : Home Assistant

1. **Entités** : elles apparaissent seules, par MQTT. On trouve l'appareil « OpenQiara Caméra » et un appareil par capteur, sous Paramètres, Appareils et services, MQTT.
2. **Alarme** : le clavier, la sirène et les détecteurs se pilotent comme avant, seuls ou avec Alarmo. Avec Alarmo, le code du clavier se dépose par `PUT http://<caméra>/api/v1/kpd/codes` avec `{"codes": [{"password": "1234", "label": "Alarmo"}]}` (identifiant `admin`) ; l'ancien chemin `/api/v1/kpd/code` de la V15 n'existe plus.
3. **Alertes** :
   1. dans `configuration.yaml`, ajoutez une fois :

      ```yaml
      homeassistant:
        packages: !include_dir_named packages
      ```

   2. copiez `home-assistant/packages/openqiara_claude_v16.yaml` et `home-assistant/packages/openqiara_claude_v17_mise_a_jour_signee.yaml` dans `/config/packages/` (et retirez `openqiara_claude_v15.yaml` si vous l'aviez : les identifiants des automatisations ne portent plus de numéro de version) ;
   3. vérifiez la configuration (Outils de développement, YAML) et redémarrez.

   Le premier paquet ajoute 8 automatisations : caméra hors ligne et retour, aucune image servie parce que le codec diffère du réglage et retour, détecteur de mouvement remis à zéro après un redémarrage de la caméra, redémarrage par QIARA Plus, mise à jour en essai trop longue, carte presque pleine. Le second en ajoute 4 pour la mise à jour signée : essai, installation, retour arrière, refus.
4. **Tableau de bord** : `home-assistant/tableau-de-bord-camera.yaml` est une vue prête, avec l'état, les réglages d'image et la maintenance. Collez-la dans l'éditeur YAML brut d'un tableau de bord.
5. **Image en direct** : `rtsp://<adresse de la caméra>:8554/openqiara`, à lire avec Frigate, go2rtc ou l'intégration « Caméra générique ».
   - En H.265, le navigateur lit par WebRTC : Frigate 0.16.3 et plus, Home Assistant 2026.5.3 et plus, Chrome 136 et plus, ou les applications Home Assistant.
   - Firefox ne lit pas le H.265 : prévoyez une sortie H.264 dans go2rtc.
6. **Interface web de la caméra** : ouvrez `http://<adresse de la caméra>` **dès la fin de l'installation** et choisissez le mot de passe administrateur. Tant qu'il n'est pas choisi, n'importe quel appareil du réseau local peut le fixer.

### Étape 8 : changer un réglage plus tard

Tous les réglages s'écrivent de la même façon :

```
ssh root@<adresse de la caméra> sh /media/oqc/reglage.sh codec h264
```

Autres exemples : `debit 3000000`, `image-cle 2`, `detection non`, `reglages-image verrouilles`. La caméra redémarre pour appliquer le réglage. Les réglages d'image (luminosité, vision de nuit…) se changent directement dans Home Assistant.

## En cas de problème

| Symptôme | Que faire |
|---|---|
| La caméra devient rouge, ou reste introuvable sur le réseau | Voir [La caméra devient rouge](#la-caméra-devient-rouge) |
| L'outil refuse la carte | Ce n'est pas le bon disque, ou la carte n'est pas celle d'une Qiara : vérifiez avec `lsblk` ou `diskutil list` |
| Windows : le lecteur n'apparaît pas dans WSL | Lancez `wsl --update`, prenez un lecteur de carte USB externe, relancez PowerShell en administrateur |
| Windows : « lancer PowerShell en tant qu'administrateur » | Clic droit sur PowerShell, Exécuter en tant qu'administrateur |
| La caméra n'apparaît pas dans Home Assistant | Attendez 15 minutes, puis lancez la commande de l'étape 6. Vérifiez l'adresse et le compte MQTT. |
| L'image ne s'affiche pas dans le navigateur | H.265 : utilisez Chrome ou l'application Home Assistant, ou passez en H.264 (étape 8) |
| HomeKit ne voit pas la caméra | HomeKit n'accepte que le H.264 : `reglage.sh codec h264` |
| La mise à niveau signale une clé d'hôte changée | La caméra a régénéré sa clé : l'outil indique quel fichier effacer |

### La caméra devient rouge

La cause la plus courante est un nom de Wi-Fi inexact : majuscules, espaces et tirets comptent. La caméra ne connaît que le 2,4 GHz.

1. Laissez la caméra branchée au moins 3 minutes, puis débranchez-la et remettez la carte dans l'ordinateur.
2. Demandez le diagnostic. Il lit le journal de la caméra, explique où la connexion s'est arrêtée et n'écrit rien sur la carte :
   - Windows (PowerShell administrateur) : `powershell -ExecutionPolicy Bypass -File .\Preparer-carte-SD.ps1 -Diagnostic`
   - Linux et macOS : `sudo bash preparer-carte-sd.sh --disque sdX --diagnostic`
3. Si le Wi-Fi est en cause, corrigez `WIFI_SSID` et `WIFI_MOT_DE_PASSE` dans `configuration.txt`, puis lancez la même commande avec `-CorrigerWifi` (Windows) ou `--wifi-seul` (Linux et macOS). Seuls le nom et le mot de passe changent : la carte n'est pas refaite, et `/data` est sauvegardée avant.
4. Remettez la carte dans la caméra : l'installation reprend seule.

Le rapport `diagnostic-carte-<date>.txt` ne contient aucun mot de passe, mais il contient le nom de votre Wi-Fi : relisez-le avant de le joindre à un ticket.

## Revenir en arrière

Dans cet ordre, sur la caméra :

1. services du cloud : `sh /media/oqc/services-cloud.sh retour` ;
2. QIARA Plus : `sh /media/oqc/qp-setup.sh uninstall --yes`.

Pour restaurer la carte complète, avec la sauvegarde `sauvegarde-carte-<date>/`, suivez la procédure de [LISEZ-MOI.md](LISEZ-MOI.md#4-après-linstallation).

## Contenu du dépôt

| Dossier | Contenu |
|---|---|
| `paquet/` | Le paquet prêt à l'emploi : binaires ARM compilés de façon reproductible, outils et mode d'emploi |
| `installation/` | Outils de l'ordinateur : préparation de la carte SD, mise à niveau par SSH, scripts Windows, configuration |
| `camera/oqc/` | Installeur exécuté par la caméra, réglages vidéo, neutralisation des services du cloud |
| `openqiara/` | Sources d'OpenQiara (Go), avec les modifications de cette distribution, dont `cmd/oqsign` (signature) et `internal/sigupdate` (mise à jour signée) |
| `qiara-plus/` | Sources, outils construits (`dist/`) et suites d'essais de QIARA Plus |
| `home-assistant/` | Paquets d'alertes (caméra, mise à jour signée) et vue de tableau de bord |
| `essais/simulateur-windows/` | Simulateur des scripts Windows : faux `wsl.exe` et `usbipd.exe`, 32 scénarios, rejeu sous Linux |
| `essais/carte-sd/` | Fausse carte SD et essais du contrôle du Wi-Fi, du diagnostic et de la correction (34 essais) |
| `outils/` | Mesure d'un flux RTSP (H.264 et H.265) |

Le mode d'emploi complet, également présent dans le zip, est [LISEZ-MOI.md](LISEZ-MOI.md). Pour reconstruire le paquet : `sh construire-paquet.sh`. Il faut Go 1.26.12, zig 0.17.0, UPX et zip (`build-arm.sh` refuse d'autres versions de Go et de zig), et les binaires obtenus sont identiques à ceux du paquet.

## État des essais

- **Caméra réelle, V18** : installée le 23/12/2026 sur la caméra de l'auteur, alarme désarmée, essai puis validation par QIARA Plus (4 minutes), sans coupure du Wi-Fi. Contrôlés après, cache ouvert : H.265 1080p, 592 images lues en 20 secondes, aucune erreur de décodage. Armement et désarmement au clavier avec Alarmo réussis. La détection de personnes sous alarme et un déclenchement réel n'ont pas été essayés avec cette version.
- **Banc, V18** : V17 et V18 comparées sur un noyau ARM complet émulé (flux H.265 en RTSP et HLS, capteurs, sirène, cache, coupure du courtier MQTT) ; deux relectures indépendantes ; aller et retour V17/V18 avec une configuration identique.
- **Caméra réelle, V17** : installée le 21/11/2026 sur la caméra de l'auteur par la mise à niveau manuelle, alarme désarmée, essai puis validation par QIARA Plus (4 minutes). Contrôlés après : journal sans erreur, mémoire normale, vidéo H.265 à 2,5 Mbit/s réglée, capteurs, sirène et clavier joignables, 93 entités disponibles dans Home Assistant. L'image n'a pas été contrôlée à cette occasion (cache fermé). La première vérification de mise à jour signée répond « dépôt injoignable » tant qu'aucune release signée n'est publiée : comportement attendu.
- **Caméra réelle, V16** : le code de la V16 tourne sur la caméra de l'auteur (H.265 à 2,5 Mbit/s, QIARA Plus, clavier avec Alarmo), après deux relectures indépendantes du code et une batterie d'essais (tests Go sur la vraie racine ARM, flux H.265 réel servi, flux H.264 inattendu écarté, retour arrière vers la version précédente, coupures de courant).
- **Banc d'essai neuf**, avec une carte d'origine simulée et qemu-arm :
  - préparation de la carte, installation et rapport ;
  - mise à niveau par SSH d'une caméra sous OpenQiara rc22, d'une caméra sous V15, et relance ;
  - changement de réglage ;
  - reprises après coupure.
- **Code** : tests Go de la V18 (28 paquets, avec détection des accès concurrents, Go 1.26.12) : 559 réussis, 7 ignorés, 0 échec. Pour la V17 : les paquets touchés, rejoués sous qemu ARMv7 : 371 réussis, 0 échec ; 13 suites QIARA Plus (341 contrôles) sur le vrai shell de la caméra émulé, sans échec ; construction du binaire deux fois avec la même somme SHA-256.
- **Windows** : les deux scripts sont éprouvés par le simulateur sous Windows PowerShell 5.1 réel (32 scénarios sur 32 sur la V18, le 23/12/2026). La recherche des réseaux Wi-Fi a été essayée sur un vrai PC Windows 11.
- **Contrôle du Wi-Fi, diagnostic, correction** : 34 essais sur 34 sur une fausse carte SD, dont une écriture en panne (la carte est remise dans son état de départ). Pas encore essayés sur une vraie carte, ni avec le journal réel d'une caméra qui n'a pas trouvé son Wi-Fi.
- **Reste à confirmer sur du vrai matériel** : la reconnaissance du lecteur de carte par usbipd-win et WSL, macOS, et une première installation complète par un autre utilisateur.

Retours bienvenus par les [issues](../../issues) du dépôt.

## Limites connues

- **HomeKit** : H.264 seulement.
- **Mise à jour signée** : elle ne vérifie la vidéo qu'à cache ouvert, ne relance jamais alarme armée et ne protège pas une première installation à la main. Le Wi-Fi de la caméra peut décrocher plusieurs minutes pendant le téléchargement de 15 Mo (constaté une fois) : QIARA Plus le rétablit.
- **Une seule caméra par Home Assistant** : OpenQiara donne des identifiants fixes à ses entités.
- **Flux RTSP** : il n'a pas de mot de passe ; toute machine du réseau local peut le lire. Coupez-le dans l'interface web si vous ne vous en servez pas.
- **Adresse du courtier MQTT** : IPv4 ou nom, pas d'IPv6. Le TLS se règle ensuite dans l'interface web de la caméra.

## Licence et origine

- Licence MIT, voir [LICENSE](LICENSE).
- OpenQiara : © Caligone et contributeurs ([dépôt d'origine](https://github.com/Caligone/openqiara)). Merci à lui : sans son travail, rien de ceci n'existerait. Les améliorations lui sont proposées dans le [ticket #64](https://github.com/Caligone/openqiara/issues/64) et par des PR successives (première : [#72](https://github.com/Caligone/openqiara/pull/72)).
- OpenQIARA Claude V18 et QIARA Plus v10 : © 2026 Vins069. Écrits avec Claude (Anthropic).
- Projet indépendant, affilié ni à Qiara, ni à Cofidur, ni à Free.
