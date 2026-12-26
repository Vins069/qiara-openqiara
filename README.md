# OpenQIARA Claude V20 et QIARA Plus v10

Distribution prête à l'emploi d'[OpenQiara](https://github.com/Caligone/openqiara) pour les caméras **Qiara**, le modèle rond à cache (« HOMELABCAM »). Elle remet la caméra et ses capteurs 868 MHz en service **en local, dans Home Assistant**, sans le cloud Qiara, arrêté depuis octobre 2025.

**Télécharger** : [paquet/OpenQIARA-Claude-V20.zip](paquet/OpenQIARA-Claude-V20.zip). Son empreinte SHA-256 est dans [paquet/OpenQIARA-Claude-V20.zip.sha256](paquet/OpenQIARA-Claude-V20.zip.sha256). La [dernière release](../../releases/latest) porte la version signée pour la mise à jour automatique (`update.json`, `update.json.sig`, `openqiarad-claude-v20`) et l'outil `oqsign`.

## Qu'est-ce que c'est ?

Le kit Qiara comprend une caméra, des détecteurs d'ouverture et de mouvement, une sirène et un clavier. La caméra sert aussi de centrale radio pour les capteurs. Quand le cloud s'est arrêté, l'application et l'alarme ont cessé de fonctionner.

[OpenQiara](https://github.com/Caligone/openqiara), écrit par Caligone, remplace la partie cloud par un petit programme qui tourne directement sur la caméra. Il pilote la radio des capteurs, fait tourner l'alarme et publie tout dans Home Assistant par MQTT.

**OpenQIARA Claude V20** reprend OpenQiara v0.1.0-rc.23 et y ajoute la vidéo H.265, les réglages d'image, la santé de la caméra, une installation sans édition à la main et, depuis la V17, la mise à jour automatique signée. **QIARA Plus v10** est une couche de fiabilité installée à côté : elle relance ce qui se bloque et permet de revenir en arrière après une mise à jour ratée.

```
 Capteurs 868 MHz ──radio──► Caméra Qiara ──MQTT──► Home Assistant (+ Alarmo)
 (ouverture, mouvement,      OpenQIARA Claude V20
  sirène, clavier)           QIARA Plus v10       ──RTSP──► Frigate, go2rtc, lecteur vidéo
```

Rien ne sort de votre réseau : ni image, ni donnée de capteur. Vers Internet, la caméra fait quatre choses : se mettre à l'heure ; résoudre des noms (DNS, serveur 8.8.8.8) ; lire, toutes les 12 heures, la dernière version signée publiée sur GitHub (mise à jour automatique, que vous pouvez couper à tout moment) ; et, au démarrage seulement, le service VPN d'origine du constructeur peut tenter de joindre les serveurs Qiara arrêtés, avant qu'OpenQiara ne l'arrête.

## Nouveau dans la V20

### Alarme

- **La sirène n'attend plus Home Assistant** : elle reçoit l'ordre d'abord, les messages partent ensuite.
- **En mode Alarmo, un ordre donné pendant une coupure avec Home Assistant est oublié**, jamais envoyé en retard. La caméra le signale au retour (« Dernier ordre non transmis »). En mode Autonome, le clavier et la sirène marchent sans Home Assistant.
- **Au retour**, elle publie l'état du moment de chaque détecteur, et un avis daté des changements (« Changements pendant la coupure »). Une porte encore ouverte est publiée ouverte : Alarmo armé peut alors sonner.
- **Sabotage, urgence et redémarrage d'un capteur** ne sont plus renvoyés en retard : ils sont écrits dans cet avis. Une automatisation qui sonne sur « urgence » ne sonnera donc pas si Home Assistant était injoignable.
- **Risque connu** : si la caméra redémarre pendant une coupure, elle redit au retour le dernier état de chaque détecteur entendu depuis moins de 26 heures. Exception : après un long débranchement, tant qu'elle n'a pas l'heure, un état plus ancien peut aussi être redit, et Alarmo armé peut sonner. Elle n'entend rien pendant son redémarrage. Une porte refermée à ce moment-là est alors annoncée ouverte à tort, et Alarmo armé peut sonner. C'est corrigé dès que le détecteur parle à nouveau.
- **Changer de mode d'alarme** (autonome ou Alarmo) demande un redémarrage. D'ici là, l'ancien mode reste en service, une maison armée reste surveillée, et la page refuse d'armer.

### Page et vidéo

- **La vidéo, en RTSP comme dans la page, ne se lit que depuis la maison ou par un VPN**, même avec un mot de passe. Pour l'ouvrir exprès : `"allow_remote": true` dans la partie `rtsp` de `/data/openqiara.json`, puis redémarrer. Ce réglage ouvre à tout Internet la vidéo RTSP, sans mot de passe, et aussi celle de la page, qui garde son mot de passe.
- **La page ne s'affiche plus dans le cadre d'une autre page**, par exemple une carte « page web » de Home Assistant. Pour l'autoriser : `"allow_framing": true` dans la partie `web` du même fichier, puis redémarrer.
- **Sans mot de passe**, une adresse extérieure voit une connexion coupée, sans message.
- **Après cinq mots de passe faux**, chaque essai suivant attend une seconde. Personne n'est jamais bloqué.
- **Changer l'adresse du courtier MQTT** demande de retaper son mot de passe.

### Mise à jour automatique

- Une fois en V20, une version en attente (alarme armée, par exemple) est regardée de nouveau toutes les 30 minutes. La V20 elle-même arrive au rythme de l'ancienne version : 12 heures.

### Mise à niveau par SSH

- **Un script de démarrage personnel est gardé.** Il n'est remplacé que si vous répondez « o » à une question à part, jamais avec `--oui`.
- **Pas de redémarrage alarme armée** : l'installation attend le désarmement, 24 heures au plus, puis redémarre quand même.
- **Trois essais au plus** : après trois échecs, l'installation n'est plus rejouée au démarrage. Relancez l'outil.

### Home Assistant

- **Nouveau fichier d'alertes** `openqiara_claude_v20_alertes.yaml` : vidéo sans image, mise à jour en attente depuis 3 jours, changements pendant une coupure, ordre d'alarme sans effet.
- **À copier à la main** : la mise à jour de la caméra apporte les nouvelles entités, pas ce fichier (étape 7).

### Signature des mises à jour

- **Une clé de secours** est inscrite dans la caméra, à côté de la clé principale. L'une ou l'autre suffit à signer une version. La clé de secours ne sert que si la principale est perdue ou volée. Les V17 à V19 ne connaissent que la principale.
- **La clé privée est protégée par une phrase secrète** : `oqsign` la demande à la création d'une clé et à chaque signature.
- **Certificats de sécurité renouvelés** : ceux qui servent à joindre GitHub. Pas encore essayé contre le vrai GitHub.

Détails : [openqiara/docs/mise-a-jour-signee.md](openqiara/docs/mise-a-jour-signee.md).

### Passer à la V20

- **Depuis la V17, la V18 ou la V19** : la caméra l'installe d'elle-même. Votre version actuelle regarde toutes les 12 heures. Il faut à ce moment-là QIARA Plus, la mise à jour signée active, l'alarme désarmée, environ 46 Mo libres sur la carte (`/media`) et, cache ouvert, une vidéo qui fonctionne. Cache fermé, la vidéo n'est pas contrôlée.
- **Si la vidéo est absente, si la caméra redémarre souvent ou si la carte est pleine** : faites la mise à niveau SSH (étape 5b). La mise à jour automatique attend une vidéo qui coule.
- **Depuis la V16** : mise à niveau SSH (étape 5b).
- **Script de démarrage** : celui de la V20 est le même que celui de la V19. La mise à jour automatique ne le remplace pas, sauf si vous l'avez demandé (voir « Script de démarrage » plus bas).
- **Une version qui rate son essai n'est plus proposée** à cette caméra (Wi-Fi coupé pendant l'essai, par exemple). Elle recevra la suivante. Pour l'avoir quand même : mise à niveau SSH.
- **Avant toute mise à niveau SSH** : désarmez l'alarme, et gardez le dossier `sauvegarde-camera-<date>/` que l'outil crée sur votre ordinateur.

## Nouveau dans la V19

Cette version corrige les difficultés signalées par les utilisateurs ([issues](../../issues)). Le flux vidéo ne change pas : H.265, débit et réglages d'image sont ceux de la V18.

### Vidéo absente et redémarrages

- **La caméra relance elle-même la vidéo, sans redémarrer.** Si le programme vidéo du constructeur (`hlcamd`) manque depuis une minute, OpenQiara le relance avec le même codec et les mêmes réglages. Il ne le fait jamais pendant les six premières minutes après l'allumage : le démarrage normal a ainsi le temps de finir.
- **Trois relances par heure au plus.** Au-delà, ou si la vidéo relancée ne donne aucune image, QIARA Plus redémarre la caméra, comme avant.
- **Le cas corrigé** : jusqu'à la V17, si le Wi-Fi n'était pas prêt au bon moment du démarrage, la vidéo n'était jamais lancée. La caméra redémarrait alors jusqu'à trois fois en six heures, puis restait sans vidéo.
- **Caméra dont le `boot.sh` a été modifié** : OpenQiara n'y relance qu'une vidéo qu'il a vue en marche depuis l'allumage, avec exactement la même ligne de commande. Il ne retient cette ligne qu'une fois le programme vidéo en marche depuis six minutes : une vidéo arrêtée plus tôt, par exemple celle qu'un script personnel remplace peu après l'allumage, n'est jamais relancée. Si aucune vidéo n'a tenu six minutes, il ne lance rien et l'écrit une fois au journal : la caméra se comporte alors comme en V18.
- **Script d'origine et relance de votre cru** : si `post_boot.sh` relance la vidéo avec d'autres réglages et échoue, la caméra la relance avec les réglages habituels (ceux de `openqiara.json`).
- **Arrêter la vidéo à la main** : `touch /tmp/hlcamd.arret` avant d'arrêter `hlcamd`. Tant que ce fichier existe, rien n'est relancé. `rm /tmp/hlcamd.arret` y met fin. Le fichier disparaît au redémarrage de la caméra. QIARA Plus ne connaît pas cette pause : après 10 minutes sans vidéo, il redémarre la caméra.

### Mise à jour automatique

- **Visible et réglable sur la page de la caméra** : onglet Configuration, partie « Avancé », « Mises à jour », liste « Installation automatique ». La page montre l'état et la date de la dernière vérification. La mise à jour signée est active par défaut : il n'y a rien à faire.
- **État « Désactivée »** : une mise à jour coupée s'affiche « Désactivée » dans Home Assistant. Avant, elle restait affichée « À jour ».
- **Horloge pas à l'heure** : la caméra démarre en 1970 et se règle par le réseau. Tant qu'elle n'est pas à l'heure, l'état est « Dépôt injoignable » et la page dit pourquoi.
- **Même clé, numéro 19** : la V19 est signée avec la clé déjà connue des V17 et V18. Elles la reçoivent donc sans intervention.

### Script de démarrage

Le script `/data/boot.sh` lance la caméra à chaque allumage. La mise à jour signée ne remplace que le programme.

- **La V19 sait mettre ce script à jour, mais ce réglage est coupé par défaut.** Le script de la V19 n'a encore démarré aucune vraie caméra, et rien ne remettrait l'ancien tout seul s'il échouait. Il n'est pas nécessaire non plus : avec le script d'origine d'une V17 ou d'une V18, la V19 relance la vidéo elle-même.
- **Coupé, rien n'est écrit** sur la caméra pour `boot.sh`. Home Assistant (entité « Script de démarrage ») et la page disent seulement qu'un script plus récent existe.
- **Pour l'activer** : page de la caméra, Configuration, « Avancé », « Mises à jour », liste « Script de démarrage (boot.sh) », choix « Mis à jour avec la version », puis Enregistrer.
- **Ce qui se passe alors** : le script est remplacé dans la demi-heure, pour le démarrage suivant. Il faut QIARA Plus, une version validée par lui, et 1 Mo libre sur `/data`. Seul un script d'origine de la V17 ou de la V18 est remplacé. Un `boot.sh` que vous avez modifié n'est jamais touché. L'ancien est gardé dans `/data/boot.sh.avant-v19`.
- **Pour revenir à l'ancien** : `cp /data/boot.sh.avant-v19 /data/boot.sh`. Il n'est plus remplacé ensuite.
- **Autre chemin** : la mise à niveau SSH (étape 5b). Un script d'origine est remplacé, et gardé dans `/data/boot.sh.precedent`. Un script personnel est gardé, sauf si vous demandez son remplacement.

### Sécurité : page et vidéo réservées à la maison

- **Sans mot de passe, la page ne répond qu'au réseau de la maison.** C'est vrai aussi pour la vidéo, en RTSP comme dans la page. Pour un appareil d'Internet, la connexion à la page et à la vidéo est coupée, même si la box laisse passer l'IPv6.
- **Rien ne change à la maison** : Home Assistant, Frigate, go2rtc et vos navigateurs lisent la caméra comme avant. Un VPN de type Tailscale compte comme la maison.
- **Pour régler un mot de passe** : depuis la maison, page de la caméra, Configuration, « Sécurité », « Nouveau mot de passe admin » (8 caractères au moins), puis « Changer le mot de passe ». L'utilisateur est `admin`.
- **Avec un mot de passe**, la page répond à toute adresse et demande ce mot de passe. La vidéo, en RTSP comme dans la page, reste réservée à la maison ou à un VPN depuis la V20. En V19, le flux RTSP, sans mot de passe, était alors donné lui aussi à toute adresse : la V20 le réserve à la maison. N'ouvrez aucun port de la box vers la caméra, et gardez le pare-feu IPv6 de la box activé.
- **Conseil** : réglez un mot de passe même si la caméra ne sort pas de la maison. Sans lui, tout appareil du réseau peut désarmer l'alarme.

### Home Assistant

- **Nouveau paquet d'alertes** `openqiara_claude_v19_alertes.yaml`, à copier dans `/config/packages/` à côté des deux autres (étape 7). Quatre alertes : mise à jour désactivée ; aucune vérification depuis 3 jours ; horloge pas à l'heure ; page sans mot de passe. Chacune s'efface seule.
- **Deux entités nouvelles** : « Page sans mot de passe » et « Script de démarrage ».
- **L'alerte « page sans mot de passe » se déclenchera** sur une installation sans mot de passe. Réglez-en un, ou désactivez cette automatisation.

### Installation

- **Nom du Wi-Fi contrôlé** avant d'écrire la carte SD, avec un mode diagnostic et un mode correction si la caméra devient rouge ([voir plus bas](#la-caméra-devient-rouge)).
- **Ménage de la carte SD proposé** : les anciens enregistrements de l'application Qiara, que plus rien n'effaçait, peuvent être effacés. Rien n'est effacé sans votre réponse « o ». Si la carte est trop pleine pour recevoir le paquet, la mise à niveau SSH propose ce ménage d'abord, au lieu de refuser.
- **La mise à niveau SSH regarde l'alarme** : alarme armée, elle s'arrête sans rien écrire et l'explique.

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
- **Signature Ed25519** : une release non signée ou signée par une autre clé est ignorée. Une version ne peut ni être rejouée ni ramener la caméra en arrière. La clé privée reste chez son propriétaire ; la caméra ne connaît que la clé publique (deux clés publiques depuis la V20).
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

1. Téléchargez [OpenQIARA-Claude-V20.zip](paquet/OpenQIARA-Claude-V20.zip) et [son fichier .sha256](paquet/OpenQIARA-Claude-V20.zip.sha256) dans le même dossier.
2. Vérifiez que le fichier n'a pas été abîmé. La commande doit répondre « OK », ou afficher la même empreinte que le fichier `.sha256` :
   - Linux : `sha256sum -c OpenQIARA-Claude-V20.zip.sha256`
   - macOS : `shasum -a 256 -c OpenQIARA-Claude-V20.zip.sha256`
   - Windows (PowerShell) : `Get-FileHash .\OpenQIARA-Claude-V20.zip -Algorithm SHA256`
3. Décompressez le zip. Vous obtenez un dossier `OpenQIARA-Claude-V20` : toutes les commandes suivantes se lancent depuis ce dossier.

### Étape 2 : préparer Home Assistant

1. Installez un courtier MQTT s'il n'y en a pas : Paramètres, Modules complémentaires (« applications » dans les versions récentes), **Mosquitto broker**, Installer, puis Démarrer.
2. Créez un compte pour la caméra. Avec Mosquitto, un utilisateur Home Assistant dédié suffit, par exemple `camera-qiara`, avec son propre mot de passe. Tout compte du courtier peut commander la caméra, y compris désarmer : n'en donnez qu'à ce qui en a besoin. Pour limiter les droits, voir [docs/mqtt.md](openqiara/docs/mqtt.md#droits-du-courtier).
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

**Désarmez l'alarme avant de commencer.** La caméra redémarre une fois, et la radio de l'alarme s'arrête une à deux minutes : pendant ce temps, un capteur qui s'ouvre n'est pas vu. Comptez 10 à 20 minutes.

L'outil se déroule ainsi :

1. il contrôle la caméra sans rien modifier. Il lit aussi l'état de l'alarme : si elle est armée, il s'arrête et l'explique ;
2. il sauvegarde `openqiara.json`, `boot.sh` et `post_boot.sh` dans `sauvegarde-camera-<date>/`, sur votre ordinateur. Gardez ce dossier ;
3. il envoie le paquet en vérifiant les empreintes ;
4. il remplace un `boot.sh` d'origine par celui de la V20 et garde le précédent sur la caméra (`/data/boot.sh.precedent`). Un `boot.sh` personnel est gardé : il n'est remplacé que sur un « o » à une question à part (jamais avec `--oui`), et sa copie reste dans `/data/boot.sh.personnel-…` ;
5. il suit l'installation et affiche le rapport à la fin.

Avant de redémarrer, la caméra attend que l'alarme soit désarmée. Au bout de 24 heures, elle redémarre quand même. Après trois installations en échec, elle ne réessaie plus seule : relancez l'outil.

Les capteurs, la configuration MQTT et vos réglages sont gardés. Un codec ou un débit déjà choisi sur la caméra n'est pas remplacé. HomeKit actif et H.265 sont incompatibles : l'outil refuse alors et explique pourquoi.

Cas particuliers :

- **Alarme gérée par Alarmo avec un mot de passe sur la page** : l'outil ne peut pas lire l'état de l'alarme. Il le dit et vous demande de vérifier vous-même.
- **État de l'alarme illisible avec `--oui`** : l'outil s'arrête sans rien écrire.
- **Carte presque pleine** : l'outil propose d'effacer les anciens enregistrements de l'application Qiara avant d'envoyer le paquet ([détails](#la-carte-sd-est-presque-pleine)).
- **Passer outre l'alarme armée**, en connaissance de cause : option `--alarme-armee` (`-AlarmeArmee` sous Windows).
- **Sans QIARA Plus** (`QIARA_PLUS=non`) : si la V20 ne tient pas en marche, l'installeur remet le programme d'origine.

### Étape 6 : vérifier l'installation

```
ssh root@<adresse de la caméra> sh /media/oqc/installer.sh etat
```

Le rapport indique si l'installation a réussi, si la liaison MQTT est établie et si la version complète est validée. L'adresse de la caméra se trouve dans la liste des appareils de votre box.

### Étape 7 : Home Assistant

1. **Entités** : elles apparaissent seules, par MQTT. On trouve l'appareil « OpenQiara Caméra » et un appareil par capteur, sous Paramètres, Appareils et services, MQTT.
2. **Choisir qui tient l'alarme** : sur la page de la caméra, Configuration, « Alarme », « Mode ». Redémarrez la caméra après un changement.

   | | « Autonome » (réglage de départ) | « Alarmo (via Home Assistant) » |
   |---|---|---|
   | Qui décide | la caméra | Alarmo, dans Home Assistant |
   | Panneau d'alarme | « OpenQiara Alarm » | celui d'Alarmo |
   | Délais d'entrée et de sortie | ceux de la page | ceux d'Alarmo ; recopiez-les sur la page, ils servent si la caméra tombe en panne |

   Si vous utilisez Alarmo, choisissez « Alarmo ». Sinon deux alarmes vivent côte à côte, et le clavier arme celle de la caméra, pas Alarmo. La caméra envoie ses ordres à Alarmo par MQTT, sans code : Alarmo doit les accepter ainsi.

   **Codes du clavier** : page de la caméra, onglet « Alarme », « Codes clavier (KPD) ». Saisissez 4 chiffres et un libellé, puis « Ajouter ». Jusqu'à 10 codes, actifs au prochain réveil du clavier (appui sur une touche).
3. **Alertes** :
   1. dans `configuration.yaml`, ajoutez une fois :

      ```yaml
      homeassistant:
        packages: !include_dir_named packages
      ```

   2. copiez les quatre fichiers de `home-assistant/packages/` dans `/config/packages/` : `openqiara_claude_v16.yaml`, `openqiara_claude_v17_mise_a_jour_signee.yaml`, `openqiara_claude_v19_alertes.yaml` et `openqiara_claude_v20_alertes.yaml` (retirez `openqiara_claude_v15.yaml` si vous l'aviez : les identifiants des automatisations ne portent plus de numéro de version) ;
   3. vérifiez la configuration (« Outils de développement », YAML ; rangés dans Paramètres depuis Home Assistant 2026.2) et redémarrez.

   Le premier paquet ajoute 8 automatisations : caméra hors ligne et retour, aucune image servie parce que le codec diffère du réglage et retour, détecteur de mouvement remis à zéro après un redémarrage de la caméra, redémarrage par QIARA Plus, mise à jour en essai trop longue, carte presque pleine. Le second en ajoute 4 pour la mise à jour signée : essai, installation, retour arrière, refus. Le troisième, nouveau en V19, en ajoute 8 pour quatre alertes et leur fin : mise à jour désactivée, aucune vérification depuis 3 jours, horloge pas à l'heure, page sans mot de passe. Le quatrième, nouveau en V20, prévient dans quatre cas : la vidéo ne donne aucune image ; une mise à jour attend depuis 3 jours ; quelque chose s'est passé pendant une coupure (porte, mouvement, sabotage, urgence) ; un ordre d'alarme n'a eu aucun effet (mode Alarmo). Les deux premières alertes s'effacent quand tout est rétabli, les deux autres après 24 heures. Une alerte qui ne vous concerne pas se désactive dans Paramètres, Automatisations.
   4. **Vérifiez les identifiants** : Paramètres, Appareils et services, MQTT, « OpenQiara Caméra ». Une entité déjà créée par une version précédente peut porter le nom de la pièce dans son identifiant. L'alerte resterait alors muette, sans message : corrigez l'identifiant dans le fichier d'alertes. De même, l'alerte « mouvement remis à zéro » ne voit pas un détecteur dont vous avez changé l'identifiant.
4. **Tableau de bord** : `home-assistant/tableau-de-bord-camera.yaml` est une vue prête, avec l'état, les réglages d'image et la maintenance. Collez-la dans l'éditeur YAML brut d'un tableau de bord.
5. **Image en direct** : `rtsp://<adresse de la caméra>:8554/openqiara`, à lire avec Frigate, go2rtc ou l'intégration « Caméra générique ». Il porte l'image et le son de la pièce (micro de la caméra), sans mot de passe. Il n'est donné qu'aux appareils de la maison, VPN compris.
   - En H.265, le navigateur lit par WebRTC : Frigate 0.16.3 et plus, Home Assistant 2026.5.3 et plus, Chrome 136 et plus, ou les applications Home Assistant.
   - Firefox ne lit pas le H.265 : prévoyez une sortie H.264 dans go2rtc.
6. **Interface web de la caméra** : ouvrez `http://<adresse de la caméra>` **dès la fin de l'installation** et choisissez le mot de passe administrateur (Configuration, « Sécurité », « Nouveau mot de passe admin »). Tant qu'il n'est pas choisi, la page ne répond qu'aux appareils de la maison, mais n'importe lequel d'entre eux peut le fixer ou désarmer l'alarme. Un mandataire ou un tunnel installé chez vous fait passer ses visiteurs pour la maison : réglez le mot de passe avant d'en mettre un.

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
| La caméra redémarre souvent, ou « vidéo absente » | Passez à la V20 par la mise à niveau SSH (étape 5b) |
| La mise à niveau SSH s'arrête : « l'alarme n'est pas désarmée » | Désarmez l'alarme, puis relancez. Rien n'a été écrit |
| La mise à niveau SSH s'arrête : « 60000 necessaires » | La carte est pleine : voir [La carte SD est presque pleine](#la-carte-sd-est-presque-pleine) |
| La page ne répond pas depuis l'extérieur (connexion coupée) | Aucun mot de passe n'est réglé : réglez-en un depuis la maison |
| La vidéo (RTSP ou dans la page) ne se lit plus hors de la maison | C'est voulu depuis la V20 : passez par un VPN |
| Home Assistant : mise à jour signée « Désactivée » | Elle a été coupée : page de la caméra, Configuration, « Avancé », « Installation automatique » |
| Home Assistant : mise à jour signée « Dépôt injoignable » | Vérifiez l'accès à Internet de la caméra. Si l'horloge n'est pas à l'heure, la page le dit |
| Windows : « WSL ne sait pas lire ce chemin » | Le paquet est sur un partage réseau ou un lecteur amovible : copiez-le sur le disque C: |
| Windows : « sa distribution par défaut n'a pas bash » | `wsl --set-default Ubuntu`, puis relancez |
| Alerte « place », carte SD presque pleine | Voir [La carte SD est presque pleine](#la-carte-sd-est-presque-pleine) |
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

### La carte SD est presque pleine

Le dossier `/media/720p` contient les anciens enregistrements de l'application Qiara. Ce service est arrêté : plus rien ne les lit ni ne les efface. Pour connaître leur taille :

```
ssh root@<adresse de la caméra> du -sh /media/720p
```

La mise à niveau SSH (étape 5b) et la préparation de la carte SD proposent de les effacer s'ils prennent beaucoup de place (50 Mo et plus). L'effacement est définitif, et ne se fait qu'après votre réponse « o ». Le rapport d'installation dit ensuite ce qui a été fait.

Si la carte est trop pleine pour recevoir le paquet (moins de 60 Mo libres), la mise à niveau SSH ne refuse plus d'emblée : elle propose d'abord cet effacement, le fait tout de suite si vous répondez « o », puis continue. Elle ne le fait jamais avec l'option `--oui`.

Pour les effacer à la main, alarme désarmée ou non (la caméra continue de tourner) :

```
ssh root@<adresse de la caméra> 'pidof hls || find /media/720p -mindepth 1 -maxdepth 1 -exec rm -rf {} \;'
```

La commande n'efface rien si l'ancien service d'enregistrement (`hls`) tourne encore ; elle affiche alors un numéro. Le dossier `/media/720p` lui-même est gardé.

Le diagnostic à joindre à un ticket :

```
ssh root@<adresse de la caméra> 'df -h /media /data; du -sh /media/720p /media/oqc /media/qp 2>/dev/null'
```

## Revenir en arrière

Dans cet ordre, sur la caméra :

1. services du cloud : `sh /media/oqc/services-cloud.sh retour` ;
2. QIARA Plus : `sh /media/oqc/qp-setup.sh uninstall --yes`.

Pour revenir à la version précédente du programme après une mise à jour : bouton « Revenir à la version précédente » de QIARA Plus dans Home Assistant. Pour revenir à l'ancien script de démarrage : `cp /data/boot.sh.avant-v19 /data/boot.sh` (après le réglage de la page) ou `cp /data/boot.sh.precedent /data/boot.sh` (après une mise à niveau SSH). Si un script personnel a été remplacé à votre demande, sa copie est `/data/boot.sh.personnel-…`.

Pour restaurer la carte complète, avec la sauvegarde `sauvegarde-carte-<date>/`, suivez la procédure de [LISEZ-MOI.md](LISEZ-MOI.md#4-après-linstallation). **Gardez vos dossiers de sauvegarde** (`sauvegarde-carte-<date>/`, `sauvegarde-camera-<date>/`) : ils contiennent l'appairage des capteurs et votre configuration. Ils contiennent aussi vos mots de passe : ne les partagez pas.

## Contenu du dépôt

| Dossier | Contenu |
|---|---|
| `paquet/` | Le paquet prêt à l'emploi : binaires ARM compilés de façon reproductible, outils et mode d'emploi |
| `installation/` | Outils de l'ordinateur : préparation de la carte SD, mise à niveau par SSH, scripts Windows, configuration |
| `camera/oqc/` | Installeur exécuté par la caméra, réglages vidéo, neutralisation des services du cloud |
| `openqiara/` | Sources d'OpenQiara (Go), avec les modifications de cette distribution, dont `cmd/oqsign` (signature) et `internal/sigupdate` (mise à jour signée) |
| `qiara-plus/` | Sources, outils construits (`dist/`) et suites d'essais de QIARA Plus |
| `home-assistant/` | Paquets d'alertes (caméra, mise à jour signée, alertes de la V19 et de la V20) et vue de tableau de bord |
| `essais/simulateur-windows/` | Simulateur des scripts Windows : faux `wsl.exe` et `usbipd.exe`, des scénarios d'exécution, rejeu sous Linux, contrôle statique des scripts |
| `essais/carte-sd/` | Fausse carte SD et essais du contrôle du Wi-Fi, du diagnostic et de la correction (65 essais) |
| `essais/scripts-camera/` | Caméra simulée pour les scripts de la mise à niveau SSH et de l'installeur, joués avec le shell de la caméra (BusyBox ash) |
| `essais/page-web/` | Essai de la page de la caméra dans un vrai navigateur |
| `essais/banc-demon/` | Le programme complet lancé dans une caméra simulée : sirène, ordres d'alarme, page |
| `essais/banc-arm/` | QIARA Plus et le programme livré, sur un processeur ARM émulé avec le shell de la caméra |
| `essais/alertes/` | Essai des alertes de la V20 avec des filtres d'imitation |
| `essais/construction/` | Contrôle que le programme se reconstruit à l'identique, et mesure de sa mémoire |
| `outils/` | Mesure d'un flux RTSP (H.264 et H.265) ; `verifier-paquet.sh` compare le zip aux sources |

Le mode d'emploi complet, également présent dans le zip, est [LISEZ-MOI.md](LISEZ-MOI.md). Pour reconstruire le paquet : `sh construire-paquet.sh`, depuis un dépôt propre. Il faut Go 1.26.12 (demandé tout seul par le script), zig 0.17.0, UPX 4.2.2, zip 3.0 et unzip : les autres versions de Go, de zig, d'UPX et de zip sont refusées. Avec les mêmes sources, ces outils, la même date et le même numéro de version (le script les fixe lui-même), le programme obtenu est identique, octet pour octet, à celui du paquet, et le zip aussi : les dates, les droits et l'ordre de ses fichiers sont fixés. Pour la V20, cela a été vérifié sur une seule machine. `sh outils/verifier-paquet.sh` contrôle que le zip du dépôt correspond aux sources.

## État des essais

- **V20 : sur banc seulement.** Le programme de la V20 n'a encore tourné sur aucune vraie caméra. Son script de démarrage est celui de la V19, inchangé. Ses scripts Windows n'ont pas été rejoués sous Windows : ils ont seulement été relus et leur syntaxe contrôlée.
- **V20 : essais sur banc (25/12/2026)**, sans caméra, sur une machine Linux. Aucun échec.
  - **Code** : mise en forme et `go vet`, 2 contrôles ; 865 essais Go, dont 6 ignorés ; recherche d'accès concurrents sur 13 paquets ; 12 paquets rejoués sur processeur ARM émulé.
  - **Programme complet** dans une caméra simulée : 183 contrôles. Un défaut connu : sans courtier MQTT, l'alarme est prête un peu plus tard que visé.
  - **Page de la caméra** dans un vrai navigateur : 58 contrôles.
  - **Scripts de la caméra** (mise à niveau SSH et installeur), avec trois shells dont celui de la caméra (BusyBox ash) : 642 essais.
  - **Contrôle du Wi-Fi, diagnostic, correction, ménage** sur une fausse carte SD : 65 essais.
  - **QIARA Plus et programme livré** sur processeur ARM émulé : 395 contrôles, 5 défauts déjà connus. **QIARA Plus** sur la machine de construction : 287 contrôles.
  - **Scripts Windows**, sans Windows : 29 contrôles de leur texte, et 10 contrôles sur les textes et les précautions des scripts.
  - **Vidéo H.264 et H.265** (choix du codec) : 51 contrôles. **Paquet** : zip comparé aux sources, 28 contrôles.
  - **Failles connues** : 2 contrôles (programme pour PC et pour la caméra). Une même faille connue apparaît dans les 2 (bibliothèque utilisée par HomeKit, sans correctif publié) ; aucune autre.
  - **Aller et retour** V19, V20, V19 joué sur banc.
- **Pas encore essayé avec la V20** : une vraie caméra ; la mise à jour automatique depuis une V17, V18 ou V19 ; la mise à niveau SSH et la carte SD sur du vrai matériel ; les scripts Windows sous Windows ; la connexion à GitHub avec les nouveaux certificats ; la reconstruction sur une autre machine.
- **V19 sur une caméra réelle** : le programme de la V19 tourne sur la caméra de l'auteur depuis le 24/12/2026, sans que son script de démarrage ait été remplacé. Le script de démarrage de la V19, lui, n'a encore démarré aucune vraie caméra.
- **V19 : essais sur banc (24/12/2026).** Ce qui suit a été obtenu sans caméra, sur une machine Linux, et sur un PC Windows 11 pour les scripts Windows.
  - **Code** : `go vet` sans message ; tests Go avec détection des accès concurrents (Go 1.26.12) : 31 paquets, 723 essais, 715 réussis, 8 ignorés, 0 échec. Le flux H.265 servi est comparé image par image avec et sans le filtre des adresses : identique.
  - **Scripts de la caméra** (mise à niveau SSH et installeur) : caméra simulée, 7 cas, 90 contrôles, joués avec trois shells dont celui de la caméra (BusyBox ash) : 270 réussis sur 270. La commande `timeout`, absente de la vraie caméra, l'est aussi du banc.
  - **Page de la caméra** dans un vrai navigateur (Chromium) : 31 contrôles sur 31.
  - **Contrôle du Wi-Fi, diagnostic, correction, ménage** : 41 essais sur 41 sur une fausse carte SD.
  - **QIARA Plus** (inchangé depuis la V18) : 10 suites rejouées, 271 contrôles, 0 échec, sur la machine de construction et non sur le shell de la caméra émulé. Trois suites demandent le banc ARM et n'ont pas été rejouées.
  - **Paquet** : binaire ARM construit deux fois, même empreinte ; zip comparé aux sources, 28 contrôles sans écart.
  - **Scripts Windows** : contrôle statique (29 contrôles) ; simulateur rejoué le 24/12/2026 sous Windows PowerShell 5.1 sur un PC Windows 11 : 37 scénarios, 0 échec.
- **Pas encore essayé avec la V19** : le démarrage d'une vraie caméra avec son script de démarrage ; la relance de la vidéo par la caméra sur le vrai matériel ; le passage automatique d'une V17 ou d'une V18 à la V19 ; les nouvelles alertes dans un vrai Home Assistant ; la mise à niveau SSH sur une vraie caméra.
- **Alertes de la V20** : lues et essayées avec des filtres d'imitation, pas dans un vrai Home Assistant.
- **Caméra réelle, V18** : installée le 23/12/2026 sur la caméra de l'auteur, alarme désarmée, essai puis validation par QIARA Plus (4 minutes), sans coupure du Wi-Fi. Contrôlés après, cache ouvert : H.265 1080p, 592 images lues en 20 secondes, aucune erreur de décodage. Armement et désarmement au clavier avec Alarmo réussis. La détection de personnes sous alarme et un déclenchement réel n'ont pas été essayés avec cette version.
- **Banc, V18** : V17 et V18 comparées sur un noyau ARM complet émulé (flux H.265 en RTSP et HLS, capteurs, sirène, cache, coupure du courtier MQTT) ; deux relectures indépendantes ; aller et retour V17/V18 avec une configuration identique.
- **Caméra réelle, V17** : installée le 21/11/2026 sur la caméra de l'auteur par la mise à niveau manuelle, alarme désarmée, essai puis validation par QIARA Plus (4 minutes). Contrôlés après : journal sans erreur, mémoire normale, vidéo H.265 à 2,5 Mbit/s réglée, capteurs, sirène et clavier joignables, 93 entités disponibles dans Home Assistant. L'image n'a pas été contrôlée à cette occasion (cache fermé). La première vérification de mise à jour signée répond « dépôt injoignable » tant qu'aucune release signée n'est publiée : comportement attendu.
- **Caméra réelle, V16** : le code de la V16 tourne sur la caméra de l'auteur (H.265 à 2,5 Mbit/s, QIARA Plus, clavier avec Alarmo), après deux relectures indépendantes du code et une batterie d'essais (tests Go sur la vraie racine ARM, flux H.265 réel servi, flux H.264 inattendu écarté, retour arrière vers la version précédente, coupures de courant).
- **Banc d'essai neuf**, avec une carte d'origine simulée et qemu-arm :
  - préparation de la carte, installation et rapport ;
  - mise à niveau par SSH d'une caméra sous OpenQiara rc22, d'une caméra sous V15, et relance ;
  - changement de réglage ;
  - reprises après coupure.
- **Code, V18 et V17** : tests Go de la V18 (28 paquets, avec détection des accès concurrents, Go 1.26.12) : 559 réussis, 7 ignorés, 0 échec. Pour la V17 : les paquets touchés, rejoués sous qemu ARMv7 : 371 réussis, 0 échec ; 13 suites QIARA Plus (341 contrôles) sur le vrai shell de la caméra émulé, sans échec ; construction du binaire deux fois avec la même somme SHA-256.
- **Windows, V18** : les deux scripts ont été éprouvés par le simulateur sous Windows PowerShell 5.1 réel (32 scénarios sur 32, le 23/12/2026). La recherche des réseaux Wi-Fi a été essayée sur un vrai PC Windows 11.
- **Contrôle du Wi-Fi, diagnostic, correction** : essayés sur une fausse carte SD seulement, dont une écriture en panne (la carte est remise dans son état de départ). Pas encore essayés sur une vraie carte, ni avec le journal réel d'une caméra qui n'a pas trouvé son Wi-Fi.
- **Reste à confirmer sur du vrai matériel** : la reconnaissance du lecteur de carte par usbipd-win et WSL, macOS, et une première installation complète par un autre utilisateur.

Retours bienvenus par les [issues](../../issues) du dépôt.

## Limites connues

- **HomeKit** : H.264 seulement.
- **Mise à jour signée** : elle ne vérifie la vidéo qu'à cache ouvert, ne relance jamais alarme armée et ne protège pas une première installation à la main. Le Wi-Fi de la caméra peut décrocher plusieurs minutes pendant le téléchargement de 15 Mo (constaté une fois) : QIARA Plus le rétablit.
- **Une seule caméra par Home Assistant** : OpenQiara donne des identifiants fixes à ses entités.
- **Flux RTSP** : il n'a pas de mot de passe ; toute machine de la maison peut voir l'image et entendre le son. Coupez-le dans l'interface web si vous ne vous en servez pas.
- **Script de démarrage** : celui de la V20, le même que celui de la V19, n'a encore démarré aucune vraie caméra. Son remplacement automatique est coupé par défaut ; la mise à niveau SSH et la carte SD le posent.
- **Ports de la caméra** : le script de démarrage ouvre tous les ports de la caméra, services du constructeur compris. En IPv6, la caméra ne filtre rien (son système n'a pas `ip6tables`) : seul le pare-feu de la box la protège. Gardez la caméra derrière votre box, sans redirection de port, avec le pare-feu IPv6 de la box activé. Un réglage, éteint par défaut, coupe l'IPv6 du Wi-Fi (voir [docs/install.md](openqiara/docs/install.md)) ; il est sans effet si HomeKit est activé. **Pas encore essayé sur une caméra.**
- **Vidéo relancée sans image** : dans ce cas rare, le redémarrage par QIARA Plus arrive plus tard qu'en V18 (vers 20 minutes de marche au lieu de 12).
- **Adresse du courtier MQTT** : IPv4 ou nom, pas d'IPv6. Le TLS (liaison chiffrée) se règle par fichier sur la caméra, pas dans sa page : voir [docs/mqtt.md](openqiara/docs/mqtt.md#tls--mtls).

## Licence et origine

- Licence MIT, voir [LICENSE](LICENSE).
- OpenQiara : © Caligone et contributeurs ([dépôt d'origine](https://github.com/Caligone/openqiara)). Merci à lui : sans son travail, rien de ceci n'existerait. Les améliorations lui sont proposées dans le [ticket #64](https://github.com/Caligone/openqiara/issues/64) et par des PR successives (première : [#72](https://github.com/Caligone/openqiara/pull/72)).
- OpenQIARA Claude V20 et QIARA Plus v10 : © 2026 Vins069. Écrits avec Claude (Anthropic).
- Projet indépendant, affilié ni à Qiara, ni à Cofidur, ni à Free.
