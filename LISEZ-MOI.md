# OpenQIARA Claude V20 et QIARA Plus v10

Distribution prête à l'emploi d'[OpenQiara](https://github.com/Caligone/openqiara) pour les caméras Qiara (modèle rond à cache, « HOMELABCAM ») reliées à Home Assistant. Elle s'installe en copiant un paquet sur la carte microSD de la caméra, ou par SSH sur une caméra qui fait déjà tourner OpenQiara. La caméra termine ensuite l'installation seule, puis rédige un rapport.

Par rapport à OpenQiara v0.1.0-rc.23, elle apporte :

- **la vidéo H.265** (moitié du débit à qualité égale), avec un débit et une image clé réglables. Le codec servi est celui de la configuration : si la caméra en produit un autre, rien n'est servi et Home Assistant le signale, au lieu d'un flux mal étiqueté ;
- **les réglages d'image de l'application Qiara dans Home Assistant** : luminosité, saturation, contraste, clarté, vision de nuit, rotation, réglages de nuit ;
- **la santé de la caméra et la qualité de l'air** dans Home Assistant ;
- **une meilleure résistance** aux coupures du Wi-Fi et de l'alimentation ;
- **QIARA Plus**, une couche de fiabilité : lanceur à quatre emplacements (factory, prev, good, new), surveillant, mise à jour avec essai puis retour arrière automatique.

**Nouveau dans la V20** (par rapport à la V19) :

- **alarme** : la sirène reçoit l'ordre d'abord. En mode Alarmo, un ordre donné pendant une coupure avec Home Assistant est oublié et signalé, jamais envoyé en retard ; en mode Autonome, le clavier et la sirène marchent sans Home Assistant. Au retour : l'état du moment de chaque détecteur (une porte encore ouverte peut faire sonner Alarmo armé) et un avis daté des changements. Sabotage, urgence et redémarrage d'un capteur ne sont plus renvoyés en retard : ils sont dans cet avis (une automatisation qui sonne sur « urgence » ne sonnera donc pas si Home Assistant était injoignable). Risque connu : si la caméra redémarre pendant une coupure, une porte refermée pendant ce redémarrage est annoncée ouverte à tort au retour, et Alarmo armé peut sonner ; c'est corrigé dès que le détecteur parle à nouveau. Exception : après un long débranchement, tant qu'elle n'a pas l'heure, un état plus ancien peut aussi être redit, et Alarmo armé peut sonner. Après un changement de mode (autonome ou Alarmo), l'ancien mode reste en service jusqu'au redémarrage : une maison armée reste surveillée, et la page refuse d'armer ;
- **la vidéo, en RTSP comme dans la page, est réservée à la maison ou à un VPN**, même avec un mot de passe. Pour l'ouvrir exprès : `"allow_remote": true` dans la partie `rtsp` de `/data/openqiara.json`, puis redémarrer. Ce réglage ouvre à tout Internet la vidéo RTSP, sans mot de passe, et aussi celle de la page, qui garde son mot de passe ;
- **page** : elle ne s'affiche plus dans le cadre d'une autre page, comme une carte « page web » de Home Assistant (pour l'autoriser : `"allow_framing": true` dans la partie `web` du même fichier, puis redémarrer). Sans mot de passe, une adresse extérieure voit une connexion coupée, sans message. Après cinq mots de passe faux, chaque essai attend une seconde, sans jamais bloquer. Changer l'adresse du courtier MQTT demande de retaper son mot de passe ;
- **mise à niveau par SSH** : un script de démarrage personnel est gardé ; pas de redémarrage alarme armée pendant 24 heures au plus ; trois essais au plus ;
- **Home Assistant** : nouveau fichier `openqiara_claude_v20_alertes.yaml`, à copier à la main (§ 3).

Le flux vidéo ne change pas. Une caméra sous V17, V18 ou V19 passe à la V20 d'elle-même : sa version actuelle regarde toutes les 12 heures. Il faut à ce moment-là QIARA Plus, la mise à jour signée active, l'alarme désarmée, environ 46 Mo libres sur `/media` et, cache ouvert, une vidéo qui fonctionne. Si la vidéo est absente ou si la carte est pleine, utiliser `mettre-a-niveau.sh` (§ 2 b).

**Nouveau dans la V19** (par rapport à la V18) :

- **vidéo relancée par la caméra, sans redémarrage** : si le programme vidéo du constructeur (`hlcamd`) manque depuis une minute, OpenQiara le relance avec le même codec et les mêmes réglages. Jamais pendant les six premières minutes après l'allumage. Trois relances par heure au plus, puis QIARA Plus prend le relais comme avant. Sur une caméra dont le `boot.sh` a été modifié, seule une vidéo qui a tourné au moins six minutes depuis l'allumage est relancée. Pour arrêter la vidéo à la main : `touch /tmp/hlcamd.arret` avant d'arrêter `hlcamd` (voir § 4) ;
- **mise à jour signée visible et réglable sur la page** : Configuration, « Avancé », « Mises à jour », liste « Installation automatique », avec l'état et la date de la dernière vérification. Coupée, elle s'affiche « Désactivée » dans Home Assistant (avant : « À jour ») ;
- **script de démarrage (`boot.sh`)** : la V19 sait le mettre à jour après une mise à jour signée, mais ce réglage est **coupé par défaut**. Le script de la V19 n'a encore démarré aucune vraie caméra, et rien ne remettrait l'ancien tout seul. Il n'est pas nécessaire : avec le script d'origine d'une V17 ou d'une V18, la V19 relance la vidéo elle-même. Pour l'activer, ou pour poser le script autrement : voir § 4 ;
- **page et vidéo réservées à la maison tant qu'aucun mot de passe n'est réglé** : sans mot de passe, la page et le flux vidéo ne répondent qu'aux appareils du réseau de la maison. Pour régler un mot de passe : voir § 3 ;
- **Home Assistant** : nouveau paquet d'alertes `openqiara_claude_v19_alertes.yaml` (mise à jour désactivée, aucune vérification depuis 3 jours, horloge pas à l'heure, page sans mot de passe) ; entités « Page sans mot de passe » et « Script de démarrage » ;
- **installation** : nom du Wi-Fi contrôlé, diagnostic et correction de la carte, ménage des anciens enregistrements de l'application Qiara proposé (`/media/720p`), jamais fait sans une réponse « o » ;
- **mise à niveau par SSH** : elle lit l'état de l'alarme et s'arrête si elle est armée ; carte pleine, elle propose le ménage avant de refuser ; son rapport dit la version réellement en service.

Le flux vidéo ne change pas.

**Nouveau dans la V18** (par rapport à la V17) :

- **protection contre les autres sites** : une page web ouverte dans un navigateur de la maison ne peut plus envoyer d'ordre à la caméra (désarmement, codes du clavier) ni lire ses réponses (reprise d'OpenQiara rc.35) ;
- **capteur muet = indisponible** dans Home Assistant : le détecteur, sa batterie et celle de la sirène passent « indisponible » quand la radio ne les entend plus (30 min pour la sirène, 26 h pour les autres). La sirène elle-même reste toujours commandable : Home Assistant n'envoie aucun ordre à une entité indisponible (reprise adaptée de la rc.30) ;
- **« Pile faible » de la sirène**, à 20 % ou moins (rc.30) ;
- **sirène muette** : elle est interrogée, la caméra ne redémarre plus pour rien (rc.28) ;
- **démarrage** : la vidéo attend jusqu'à 2 min que le Wi-Fi soit prêt (rc.29, dans `boot.sh` : installations neuves et mises à niveau par `mettre-a-niveau.sh`) ;
- **construction avec Go 1.26.12** et bibliothèques à jour : 6 failles connues corrigées. La septième concerne la bibliothèque de HomeKit, sans correctif publié, et HomeKit est coupé en H.265.

Rien ne change dans la vidéo : le H.265 et tous ses réglages sont ceux de la V17.

**Nouveau dans la V17** (par rapport à la V16) :

- **mise à jour automatique signée** : la caméra se met à jour d'elle-même depuis le dépôt `Vins069/qiara-openqiara`, uniquement avec une version signée (Ed25519) par son propriétaire. Active dès l'installation, une vérification toutes les 12 h. L'installation passe par QIARA Plus (essai, validation, retour arrière automatique), jamais alarme armée, et seulement si la vidéo coule ; la nouvelle version vérifie ensuite elle-même que la vidéo revient, sinon la précédente est remise. Pour la couper : `PUT /api/v1/update/signed` avec `{"enabled":false}` ;
- **correction** : un détecteur de mouvement n'est plus retenu « en alarme » à la fin du délai de sortie (l'alarme pouvait se déclencher à cause du passage de la personne qui part) ;
- **construction avec Go 1.26.11** : plus aucune faille connue de la bibliothèque standard (29 avec Go 1.26.1) ;
- **paquet Home Assistant** `openqiara_claude_v17_mise_a_jour_signee.yaml` : 4 alertes (essai, installation, retour arrière, refus) ;
- **outil `oqsign`** (poste du propriétaire) : création de la paire de clés, signature, vérification. Détails : `openqiara/docs/mise-a-jour-signee.md` du dépôt.

Une caméra sous V16 passe à la V17 par `mettre-a-niveau.sh` (§ 2 b), à la main : le contrôle de la vidéo après la relance protège les mises à jour suivantes, pas cette première installation.

**Nouveau dans la V16** (par rapport à la V15) :

- base OpenQiara **v0.1.0-rc.23** : plusieurs codes pour le clavier (l'API `/api/v1/kpd/codes` remplace `/api/v1/kpd/code`), état « inconnu » d'un capteur qui n'a pas encore parlé depuis le démarrage, correctifs du projet ;
- **mises à jour de la distribution** par `mettre-a-niveau.sh`, avec l'essai et le retour arrière automatique de QIARA Plus (une mise à jour automatique signée, depuis le dépôt de la distribution, est prévue pour la V17) ;
- **codec fixé par la configuration** : plus de bascule de codec en cours de flux ni de sonde au démarrage ; un désaccord entre le réglage et hlcamd est détecté, signalé (entité « Codec vidéo différent du réglage ») et rien n'est servi tant qu'il dure ;
- **correction d'un arrêt possible d'OpenQiara** à la reconnexion MQTT quand un capteur envoyait sa température au même instant (défaut présent depuis plusieurs versions) ;
- **paquet Home Assistant** : 8 alertes, dont deux nouvelles (voir § 3).

Une caméra sous V15 passe à la V16 par `mettre-a-niveau.sh` (§ 2 b) : capteurs, réglages et QIARA Plus sont conservés.

## Ce qu'il faut

- Une caméra Qiara avec sa carte microSD, et ses capteurs 868 MHz déjà appairés.
- Un réseau Wi-Fi 2,4 GHz (mot de passe WPA2).
- Home Assistant avec un courtier MQTT (par exemple le module Mosquitto) et un compte MQTT pour la caméra.
- Une clé SSH. Pour en créer une : `ssh-keygen -t ed25519` (sous Windows, dans PowerShell, la même commande).
  - Préparation de la carte SD : seule la clé publique (`.pub`) sert, une phrase secrète ne gêne pas.
  - Mise à niveau par SSH : sous Windows, la clé ne doit pas avoir de phrase secrète (l'outil travaille sans interaction) ; sous Linux et macOS, une clé protégée fonctionne si elle est chargée dans l'agent (`ssh-add`).
- Un ordinateur :
  - **Linux** : paquet e2fsprogs, en général déjà présent ;
  - **macOS** : `brew install e2fsprogs` ;
  - **Windows 11** (ou 10 22H2) : WSL à jour avec Ubuntu (`wsl --install`, puis `wsl --update`), usbipd-win (`winget install --exact dorssel.usbipd-win`) et un **lecteur de carte USB**. Windows ne sait pas écrire les partitions Linux de la carte : le lecteur est confié à WSL le temps de l'opération. Les lecteurs intégrés à certains portables (reliés en PCIe, ou Realtek) ne passent pas dans WSL : prendre alors un lecteur USB externe.

## 1. Remplir la configuration

Ouvrir `configuration.txt` et le remplir :

- **toujours** : la clé SSH et le courtier MQTT (l'adresse seule, par exemple `192.168.1.10`) ;
- **pour la carte SD** : le Wi-Fi, avec son nom exact (majuscules, espaces et tirets comptent). L'outil le compare aux réseaux captés par l'ordinateur, quand celui-ci en donne la liste ;
- **pour la mise à niveau** : l'adresse de la caméra.

Les réglages par défaut sont ceux qui ont fait leurs preuves sur une caméra réelle : H.265, 2,5 Mbit/s, une image clé par seconde, services du cloud neutralisés, réglages d'image déverrouillés, QIARA Plus.

> HomeKit (Apple Maison) n'accepte que le H.264 : avec `HOMEKIT=oui`, mettre `CODEC=h264`. La mise à niveau d'une caméra où HomeKit est actif refuse le H.265.

Ce fichier contient vos mots de passe Wi-Fi et MQTT. Ne le partagez pas, et effacez-le après l'installation.

## 2 a. Caméra jamais modifiée : préparer la carte SD

1. Éteindre la caméra, retirer la carte microSD et la mettre dans l'ordinateur.
2. Lancer l'outil selon le système :
   - **Linux** : `lsblk` pour trouver la carte (3 partitions, environ 4 Go), puis `sudo bash preparer-carte-sd.sh --disque sdX` ;
   - **macOS** : `diskutil list` pour trouver la carte, puis `sudo bash preparer-carte-sd.sh --disque diskN` ;
   - **Windows** : dans PowerShell lancé en administrateur, `powershell -ExecutionPolicy Bypass -File .\Preparer-carte-SD.ps1`. Le script affiche les périphériques USB et demande le numéro (BUSID) du lecteur de carte, en général « Périphérique de stockage de masse USB ». Il confie le lecteur à WSL, prépare la carte, puis le rend à Windows. La sauvegarde est rangée dans le dossier du paquet.
3. Remettre la carte dans la caméra et la brancher. Le premier démarrage prend environ 2 minutes. L'installation se termine ensuite seule, et la caméra redémarre une fois : 10 à 15 minutes en tout.

L'outil reconnaît la carte avant toute autre action, et refuse un disque qui n'est pas celle d'une Qiara. Il fait ensuite une **sauvegarde** dans `sauvegarde-carte-<date>/` (image de /data et rcS.real, lisibles par vous seul). Il reformate seulement /data, ajoute seulement le dossier /media/oqc, et relit tout ce qu'il a écrit. Le reste de la carte n'est pas touché.

Ce qui est repris de l'ancien /data : **l'appairage radio d'origine** (les capteurs réapparaissent sans nouvel appairage), la licence de la détection de personnes (`iv_license`), les clés du constructeur (`passphrase`, `video.key`, `ssl/`), les réglages d'image de l'application Qiara et les microgiciels des capteurs.

Ajouter `--essai` pour tout contrôler sans rien écrire.

### La caméra devient rouge

La cause la plus courante est un nom de Wi-Fi inexact : majuscules, espaces et tirets comptent. La caméra ne connaît que le 2,4 GHz.

1. Laissez la caméra branchée au moins 3 minutes, puis débranchez-la et remettez la carte dans l'ordinateur.
2. Demandez le diagnostic. Il lit le journal de la caméra, explique où la connexion s'est arrêtée et n'écrit rien sur la carte :
   - Windows (PowerShell administrateur) : `powershell -ExecutionPolicy Bypass -File .\Preparer-carte-SD.ps1 -Diagnostic`
   - Linux et macOS : `sudo bash preparer-carte-sd.sh --disque sdX --diagnostic`
3. Si le Wi-Fi est en cause, corrigez `WIFI_SSID` et `WIFI_MOT_DE_PASSE` dans `configuration.txt`, puis lancez la même commande avec `-CorrigerWifi` (Windows) ou `--wifi-seul` (Linux et macOS). Seuls le nom et le mot de passe changent : la carte n'est pas refaite, et `/data` est sauvegardée avant.
4. Remettez la carte dans la caméra : l'installation reprend seule.

Le rapport `diagnostic-carte-<date>.txt` ne contient aucun mot de passe, mais il contient le nom de votre Wi-Fi : relisez-le avant de le joindre à un ticket.

## 2 b. Caméra déjà sous OpenQiara : mise à niveau par SSH

Les capteurs, la configuration MQTT et les réglages sont conservés.

**Désarmer l'alarme avant de commencer.** La caméra redémarre une fois, et la radio de l'alarme s'arrête une à deux minutes. Compter 10 à 20 minutes.

- **Linux et macOS** : `bash mettre-a-niveau.sh`
- **Windows** : `powershell -ExecutionPolicy Bypass -File .\Mettre-a-niveau.ps1` (la stratégie d'exécution de Windows bloque sinon les scripts téléchargés)

Déroulement :

1. contrôles, sans rien écrire. L'outil lit l'état de l'alarme : armée, il s'arrête et l'explique. Si l'alarme est gérée par Alarmo et que la page a un mot de passe, il ne peut pas lire l'état : il le dit, et c'est à vous de vérifier ;
2. sauvegarde de `openqiara.json`, `boot.sh` et `post_boot.sh` dans `sauvegarde-camera-<date>/`, sur l'ordinateur. Garder ce dossier ;
3. dépôt du paquet sur la caméra, empreintes vérifiées ;
4. un `boot.sh` d'origine est remplacé par celui de la V20, l'ancien gardé dans `/data/boot.sh.precedent`. Un `boot.sh` personnel est gardé : il n'est remplacé que sur un « o » à une question à part (jamais avec `--oui`), et sa copie reste dans `/data/boot.sh.personnel-…` ;
5. installation par la caméra, un redémarrage, puis le rapport, que l'outil affiche.

Avant de redémarrer, la caméra attend que l'alarme soit désarmée ; au bout de 24 heures, elle redémarre quand même. Après trois installations en échec, elle ne réessaie plus seule : relancer l'outil. Avec `--oui`, un état de l'alarme illisible arrête l'outil sans rien écrire.

Une version plus ancienne de QIARA Plus est mise à jour, ses emplacements et ses réglages gardés. Sans QIARA Plus (`QIARA_PLUS=non`), si la V20 ne tient pas en marche, l'installeur remet le programme d'origine.

Un codec ou un débit déjà choisi sur la caméra est gardé : la configuration ne s'applique qu'à ce qui n'a jamais été réglé. Pour changer ensuite, voir `reglage.sh` plus bas.

Options : `--essai` (`-Essai` sous Windows) contrôle tout sans rien écrire ; `--alarme-armee` (`-AlarmeArmee`) passe outre une alarme armée, en connaissance de cause.

**Carte presque pleine.** Il faut 60 Mo libres sur `/media`. S'ils manquent et que les anciens enregistrements de l'application Qiara (`/media/720p`) occupent la carte, l'outil propose de les effacer d'abord. Il ne le fait qu'après une réponse « o », jamais avec `--oui`. Pour les effacer à la main :

```
ssh root@<caméra> 'pidof hls || find /media/720p -mindepth 1 -maxdepth 1 -exec rm -rf {} \;'
```

## 3. Home Assistant

- **Entités** : elles apparaissent seules, par MQTT, sous l'appareil « OpenQiara Caméra », avec un appareil par capteur.
- **Qui tient l'alarme** : page de la caméra, Configuration, « Alarme », « Mode », puis redémarrer. « Autonome » (réglage de départ) : la caméra décide, Home Assistant affiche « OpenQiara Alarm ». « Alarmo » : Alarmo décide ; recopier ses délais sur la page. Avec Alarmo installé et le mode « Autonome », deux alarmes vivent côte à côte. La caméra envoie ses ordres à Alarmo sans code.
- **Codes du clavier** : page de la caméra, onglet « Alarme », « Codes clavier (KPD) ».
- **Alertes** : copier les quatre fichiers de `home-assistant/packages/` dans `/config/packages/` : `openqiara_claude_v16.yaml`, `openqiara_claude_v17_mise_a_jour_signee.yaml`, `openqiara_claude_v19_alertes.yaml` et `openqiara_claude_v20_alertes.yaml` (retirer `openqiara_claude_v15.yaml` s'il y est : les identifiants des automatisations ne portent plus de numéro de version). Le troisième est nouveau en V19 : mise à jour désactivée, aucune vérification depuis 3 jours, horloge pas à l'heure, page sans mot de passe ; chaque alerte s'efface seule, et celle qui ne vous concerne pas se désactive dans Paramètres, Automatisations. Le quatrième, nouveau en V20 : vidéo sans image, mise à jour en attente depuis 3 jours, changements pendant une coupure, ordre d'alarme sans effet (les deux premières s'effacent quand tout est rétabli, les deux autres après 24 heures). La mise à jour de la caméra apporte les nouvelles entités, mais ces fichiers se copient à la main. Vérifier ensuite les identifiants (Paramètres, Appareils et services, MQTT) : une entité ajoutée par une mise à jour peut porter le nom de la pièce, et l'alerte resterait muette. Le premier contient 8 automatisations : caméra hors ligne (et retour), aucune image servie parce que le codec diffère du réglage (et retour), détecteur de mouvement remis à zéro après un redémarrage de la caméra (sa « fin de mouvement » peut se perdre si la caméra redémarre pendant une détection), redémarrage par QIARA Plus, mise à jour en essai trop longue, carte presque pleine. Le mode d'emploi est en tête du fichier.
- **Tableau de bord** : la vue `home-assistant/tableau-de-bord-camera.yaml` regroupe l'état, les réglages d'image et la maintenance. Elle se colle dans l'éditeur YAML brut d'un tableau de bord.
- **Image en direct** : `rtsp://<adresse de la caméra>:8554/openqiara`, à lire avec Frigate, go2rtc ou l'intégration « Caméra générique ».
  - Le flux RTSP n'a pas de mot de passe : toute machine du réseau local peut le lire. Il porte aussi le son de la pièce (micro de la caméra). Le couper dans l'interface web si vous ne vous en servez pas. Il n'est donné qu'à la maison ou à un VPN.
  - En H.265, la lecture dans le navigateur passe par WebRTC : Frigate 0.16.3 et plus, Home Assistant 2026.5.3 et plus, Chrome 136 et plus, applications Home Assistant.
  - Firefox ne lit pas le H.265 : prévoir une sortie transcodée en H.264 dans go2rtc.
- **Interface web de la caméra** : `http://<adresse de la caméra>`. Choisir le mot de passe administrateur dès la fin de l'installation : onglet Configuration, « Sécurité », « Nouveau mot de passe admin » (8 caractères au moins), « Changer le mot de passe ». L'utilisateur est `admin`.
  - Sans mot de passe, la page et la vidéo ne répondent qu'aux appareils de la maison (adresses privées, VPN de type Tailscale, réseau de la caméra). Ailleurs : connexion coupée, sans message. Un mandataire ou un tunnel installé chez vous fait passer ses visiteurs pour la maison.
  - Sans mot de passe, n'importe quel appareil de la maison peut fixer le mot de passe ou désarmer l'alarme.
  - Avec un mot de passe, la page répond à toute adresse et le demande. La vidéo, en RTSP comme dans la page, reste réservée à la maison ou à un VPN. N'ouvrir aucun port de la box vers la caméra, et garder le pare-feu IPv6 de la box activé.

## 4. Après l'installation

- **État et rapport** : `ssh root@<caméra> sh /media/oqc/installer.sh etat`. Le rapport vérifie notamment la liaison MQTT et la validation de la version complète.
- **Changer un réglage vidéo** : `ssh root@<caméra> sh /media/oqc/reglage.sh codec h264`. Les autres réglages s'écrivent de la même façon : `debit 2500000`, `image-cle 1` (ou 2), `detection non`, `reglages-image verrouilles`. La caméra redémarre pour l'appliquer.
- **Revenir en arrière** (dans cet ordre) :
  1. sur la caméra, services du cloud : `sh /media/oqc/services-cloud.sh retour` ;
  2. sur la caméra, QIARA Plus : `sh /media/oqc/qp-setup.sh uninstall --yes` ;
  3. carte complète (caméra éteinte, carte dans un ordinateur Linux ou WSL), avec la sauvegarde `sauvegarde-carte-<date>/` :
     ```
     sudo dd if=data-p2.img of=/dev/sdX2 bs=1M
     printf 'rm /etc/init.d/rcS.real\nwrite rcS.real /etc/init.d/rcS.real\nset_inode_field /etc/init.d/rcS.real mode 0100755\n' | sudo debugfs -w /dev/sdX1
     ```
     Le dossier `/media/oqc` peut ensuite être effacé.
- **Mettre à jour la distribution** : rien à faire, la mise à jour signée installe les versions suivantes (essai puis validation, ou retour arrière automatique). Elle se règle sur la page : Configuration, « Avancé », « Mises à jour », « Installation automatique ». À la main : lancer `mettre-a-niveau.sh` d'une version plus récente (capteurs, réglages et QIARA Plus conservés).
- **Script de démarrage (`boot.sh`)** : la mise à jour signée ne remplace que le programme. Le remplacement de `boot.sh` est un réglage, coupé par défaut.
  - Coupé : rien n'est écrit. La page et Home Assistant (entité « Script de démarrage ») disent seulement qu'un script plus récent existe.
  - Pour l'activer : page, Configuration, « Avancé », « Mises à jour », « Script de démarrage (boot.sh) », choix « Mis à jour avec la version », Enregistrer.
  - Activé : le script est remplacé dans la demi-heure, pour le démarrage suivant. Conditions : QIARA Plus, version validée par lui, 1 Mo libre sur `/data`, script d'origine de la V17 ou de la V18. Un script modifié n'est jamais touché. L'ancien est gardé : `/data/boot.sh.avant-v19`.
  - Retour : `cp /data/boot.sh.avant-v19 /data/boot.sh`. Il n'est plus remplacé ensuite. Pour l'autoriser de nouveau : `rm /data/boot.sh.pose-v19`.
  - Après une mise à niveau par SSH, le script précédent est `/data/boot.sh.precedent`.
- **Arrêter la vidéo à la main** : `touch /tmp/hlcamd.arret`, puis arrêter `hlcamd`. Tant que le fichier existe, OpenQiara ne relance rien. `rm /tmp/hlcamd.arret` y met fin. Le fichier disparaît au redémarrage. QIARA Plus ne connaît pas cette pause : après 10 minutes sans vidéo, il redémarre la caméra.
- **Garder les sauvegardes** : `sauvegarde-carte-<date>/` et `sauvegarde-camera-<date>/` contiennent l'appairage des capteurs et la configuration. Elles contiennent aussi vos mots de passe : ne pas les partager.
- **Clavier avec Alarmo** : les codes se saisissent sur la page de la caméra, onglet « Alarme » (§ 3). L'ancien chemin `/api/v1/kpd/code` de la V15 n'existe plus : adapter la commande REST de Home Assistant si vous l'utilisiez.

## Ce qui change sur la caméra

| Partition | Modification |
|---|---|
| Système (p1) | `rcS.real` lance `/data/boot.sh` et garde le journal ext4 de /data (les mêmes correctifs que l'outil du projet OpenQiara). Si demandé, les fiches de démarrage de 9 services du cloud Qiara perdent leurs déclencheurs, avec une copie de sécurité. |
| /data (p2) | Version compacte d'OpenQIARA Claude V20 (4 Mo, secours « factory »), boot.sh, configuration, Wi-Fi, clé SSH, post_boot.sh, QIARA Plus, fichiers du constructeur repris. Copies de l'ancien script de démarrage : `boot.sh.avant-v16`, `boot.sh.precedent` et `boot.sh.personnel-…` (mise à niveau par SSH), `boot.sh.avant-v19` (réglage de la page). |
| /media (p3) | `/media/oqc` (installeur, rapport, outils, sauvegardes) et `/media/qp` (emplacements good, prev et new de QIARA Plus, dont la version complète d'OpenQIARA Claude V20 en service). |

## Ce qui sort de votre réseau

La caméra n'envoie ni image ni donnée hors de votre réseau : la vidéo et les capteurs ne vont qu'à votre courtier MQTT et à vos lecteurs vidéo. Restent des connexions sortantes sans contenu personnel :

- la mise à l'heure (service NTP du constructeur) ;
- la résolution de noms (DNS) : le serveur 8.8.8.8 est donné au relais DNS de la caméra ;
- la mise à jour signée : toutes les 12 h (toutes les 30 minutes tant qu'une version attend), la caméra lit le fichier `update.json` de la dernière release du dépôt GitHub réglé (`github.com`, avec les redirections vers `*.github.com`, en HTTPS), sans rien envoyer de votre installation ; le téléchargement d'une version (15 Mo) n'a lieu que si une version signée plus récente existe. Pour l'interdire : page, « Installation automatique », « Désactivée », ou `PUT /api/v1/update/signed` avec `{"enabled":false}` ;
- au démarrage seulement, le service VPN d'origine du constructeur (myriadvpn) peut tenter de joindre les serveurs Qiara arrêtés, avant qu'OpenQiara ne l'arrête.

Depuis la V19, la page de la caméra n'interroge plus GitHub quand on ouvre ses réglages de mise à jour.

## Limites connues

- **HomeKit** et **HomeKit Secure Video** : H.264 seulement.
- **Une seule caméra par Home Assistant.** OpenQiara donne à ses entités des identifiants fixes (`openqiara_...`) : deux caméras sur le même Home Assistant se confondraient, même avec deux préfixes MQTT différents.
- **Partition /data** : elle ne fait que 20 Mio. C'est pourquoi la version complète tourne depuis /media, et que /data ne garde que la version compacte comme secours. Avec `QIARA_PLUS=non`, c'est la version compacte qui tourne en permanence : elle est décompressée en mémoire à chaque démarrage et en consomme davantage (écart non mesuré sur une caméra réelle). QIARA Plus est donc recommandé.
- **Clé d'hôte SSH** : sur certaines installations, la caméra régénère sa clé d'hôte à chaque démarrage. L'outil de mise à niveau l'accepte une fois, après le redémarrage de fin d'installation, et le signale. Au passage suivant, il indique quel fichier effacer.
- **Script de démarrage de la V20** (le même que celui de la V19) : il n'a encore démarré aucune vraie caméra. Son remplacement automatique est coupé par défaut ; la carte SD et la mise à niveau par SSH le posent.
- **Ports de la caméra** : `boot.sh` ouvre tous les ports de la caméra, services du constructeur compris. En IPv6, la caméra ne filtre rien (pas d'`ip6tables`) : garder la caméra derrière la box, sans redirection de port, pare-feu IPv6 de la box activé. Un réglage, éteint par défaut, coupe l'IPv6 du Wi-Fi (voir [docs/install.md](openqiara/docs/install.md)) ; il est sans effet si HomeKit est activé. **Pas encore essayé sur une caméra.**
- **Droits MQTT** : tout compte du courtier peut commander la caméra, y compris désarmer. Voir `openqiara/docs/mqtt.md` du dépôt, « Droits du courtier ».
- **MQTT** : l'adresse du courtier se donne en IPv4 ou par son nom (pas d'adresse IPv6). Une liaison chiffrée (TLS) se règle par fichier sur la caméra (`/data/openqiara.json` et certificats), pas dans sa page : voir `openqiara/docs/mqtt.md` du dépôt.
- **Éprouvé** : la V20 l'est sur banc seulement, son programme n'a encore tourné sur aucune vraie caméra. Le programme de la V19 tourne sur la caméra de l'auteur depuis le 24/12/2026 (son script de démarrage n'a pas été remplacé) ; le reste est éprouvé sur banc (essais du code, caméra simulée pour les scripts, page dans un navigateur). La V18 et la V17 ont été installées sur une caméra réelle. Sous Windows, les deux scripts ont été éprouvés par un simulateur (`essais/simulateur-windows` du dépôt), rejoué sur la V19. Le détail et les chiffres sont dans « État des essais » du README du dépôt. Restent à confirmer sur du vrai matériel : la V20, son script de démarrage, la reconnaissance du lecteur par usbipd-win et WSL, et macOS (vérifié par relecture seulement).

## Licence et origine

- Licence MIT (voir `LICENSE`).
- OpenQiara : © Caligone et contributeurs.
- OpenQIARA Claude V20 et QIARA Plus v10 : © 2026 Vins069. Écrits avec Claude (Anthropic).
- Ce projet n'est affilié ni à Qiara, ni à Cofidur, ni à Free.
