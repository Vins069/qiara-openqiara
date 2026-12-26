# Mise à jour signée (OpenQIARA Claude V17)

La caméra peut se mettre à jour toute seule depuis le dépôt GitHub de la distribution, **mais seulement avec une
version signée par le propriétaire du dépôt**, et c'est QIARA Plus qui l'installe (essai, validation par la santé,
retour arrière automatique). C'est l'alternative de la distribution à l'installation automatique de l'amont
(`PUT /api/v1/config/update {"auto":true}`), qui reste refusée (`409`) : une release de l'amont écraserait les
ajouts de la distribution et le lanceur de QIARA Plus.

**Réglages de livraison (choix du propriétaire, 21/11/2026) : activée, dépôt `Vins069/qiara-openqiara`, une
vérification toutes les 12 h.** Les clés de publication sont gravées dans le binaire (`internal/sigupdate/keys.go`).
Une construction dont la liste est vide reste inerte : rien n'est lu sur Internet, rien n'est installé.

## Ce qui se passe

1. Toutes les 12 h par défaut (6 h au minimum, 7 jours au maximum), la première vérification 15 minutes après le
   démarrage (depuis la V20, plus tôt dans deux cas : une version annoncée mais **en attente**, par exemple alarme
   armée, est regardée de nouveau toutes les 30 minutes ; un dépôt injoignable, après 1 heure), `openqiarad` lit dans la **dernière release** du dépôt réglé (`signed_update.repo`, par défaut
   `Vins069/qiara-openqiara`) deux petits fichiers :
   `update.json` et `update.json.sig` (pour un autre canal que `stable` : `update-<canal>.json`). Adresse :
   `https://github.com/<dépôt>/releases/latest/download/<fichier>`. Pas l'API GitHub (pas de limite de requêtes).
2. Il contrôle la signature Ed25519 avec les clés gravées dans le binaire, puis le manifeste. Signature fausse :
   arrêt, rien n'est téléchargé.
3. Il décide **avant de télécharger** : version plus récente que celle qui tourne (`seq`), canal identique,
   `min_seq` satisfait, version pas déjà revenue en arrière, manifeste pas plus ancien que le plus récent déjà vu,
   numéro pas invraisemblable (plus de 1000 au-dessus du dernier connu : refusé sans être retenu, depuis la V20).
4. Garde-fous : alarme **désarmée et état connu** (jamais alarme armée, jamais état inconnu), aucun essai de
   QIARA Plus en cours, QIARA Plus présent (`qp-guard` et `qp-update`) et son surveillant vivant, place
   suffisante sur la carte (deux fois la taille du binaire plus 16 Mio : le fichier téléchargé et la copie que
   `qp-update` fait dans `new`), et **flux vidéo qui coule** avec la version en service si le cache est ouvert
   (25 unités d'image du codec réglé, dont une image clé, en 20 s) : on ne relance pas pendant un incident vidéo, et
   la nouvelle version ne doit pas être jugée sur un flux déjà absent. Cache fermé, le flux est en pause par
   conception : rien à couper ni à contrôler.
5. Il télécharge le binaire désigné dans `/media/qp/incoming` (carte SD, jamais `/data`), au plus la taille signée,
   HTTPS avec les autorités de certification embarquées, au plus 5 redirections, en HTTPS, limitées à
   `github.com`, `*.github.com` et `*.githubusercontent.com`, délai de 10 minutes. Taille et SHA-256 doivent être ceux du manifeste signé.
6. Il redemande l'état de l'alarme et contrôle de nouveau le flux vidéo, puis lance `qp-update stage <fichier> <sha256>` : QIARA Plus contrôle que c'est un
   ELF ARM 32 bits de taille plausible, le place dans `new` et pose l'essai. `qp-update` n'est jamais interrompu par
   un arrêt d'`openqiarad` (seul son délai de 3 minutes l'arrête) ; un dépôt en échec qui aurait posé l'essai l'annule.
7. Il redemande l'alarme une dernière fois, puis laisse l'ordre `restart-app` au surveillant de QIARA Plus.
   Si l'alarme s'est armée entre-temps, ou si l'ordre ne peut pas être donné, l'essai déposé est **annulé**
   (`qp-update rollback`) : la caméra reste sur sa version. L'ordre est ensuite **suivi** : tant qu'il attend le
   surveillant (qui passe toutes les 10 s), l'alarme est contrôlée chaque seconde ; armée, ou ordre non pris en
   3 minutes, l'ordre est retiré et l'essai annulé. Pris, il doit arrêter `openqiarad` dans les 2 minutes ; sinon
   (limite de 6 relances par heure du surveillant, mode passif, surveillant trop ancien) l'essai est annulé : un essai
   déposé ne part jamais au prochain démarrage venu (plantage, coupure de courant), peut-être alarme armée. Seule
   reste la fenêtre de quelques secondes entre la prise de l'ordre et l'arrêt de l'application.
8. QIARA Plus relance l'application sur `new`, la met à l'essai (180 s) et la valide par la santé, ou revient à
   `good`. À la vérification suivante, `openqiarad` constate le résultat : version en service (`installée`) ou version
   revenue en arrière (mémorisée, **jamais réessayée** ; il faut publier un `seq` plus grand). De même, une version
   **quittée** après avoir été en service (bouton « Revenir à la version précédente » de QIARA Plus, réinstallation à
   la main d'une version plus ancienne, repli de QIARA Plus) est reconnue au démarrage de la version qui tourne
   (résultat `retour-arriere`) et n'est plus réinstallée automatiquement.

9. **Contrôle du flux par la version installée.** Dès son démarrage (ou à l'ouverture suivante du cache s'il est
   fermé), la nouvelle version écoute son propre flux vidéo. Pendant l'essai, sa santé reste « non valide »
   (`app_err` : flux pas encore constaté) : QIARA Plus ne la valide pas avant. Sans flux pendant 5 minutes, cache
   ouvert, elle demande le retour : pendant l'essai `qp-update rollback`, après validation `qp-update use-prev`
   (cas d'un cache resté fermé pendant tout l'essai). Jamais alarme armée ni état inconnu : le retour attend le
   désarmement (résultat `attente`, message explicite). La version est notée en échec (`retour-arriere`, message
   « n'a pas rendu le flux vidéo ») et n'est plus proposée.

`openqiarad` ne remplace jamais `/data/openqiarad`, ne redémarre jamais la caméra et ne touche à aucun autre
emplacement de QIARA Plus.

## Fichiers publiés avec la release

| Fichier | Contenu |
|---|---|
| `openqiarad-claude-v17` (nom libre) | le binaire ARM 32 bits |
| `update.json` | manifeste signé (ci-dessous) |
| `update.json.sig` | signature en base64, une ligne |

```json
{
  "channel": "stable",
  "seq": 17,
  "version": "v0.1.0-rc.23-claude-v17",
  "issued_at": "2026-11-20T10:00:00Z",
  "asset": "openqiarad-claude-v17",
  "sha256": "…64 caractères hexadécimaux en minuscules…",
  "size": 11900000,
  "min_seq": 0
}
```

- `seq` : entier strictement croissant, **jamais réutilisé**, égal au `seq` compilé dans le binaire (voir plus bas).
  Une caméra n'installe que `seq` supérieur à celui qui tourne et à celui d'une version déjà revenue en arrière.
  La numérotation est **commune à tous les canaux** (la caméra retient le plus grand `seq` vu, quel que soit le
  canal) et **sans retour** : un `seq` publié par erreur trop grand (1000 au lieu de 21) fait refuser tous les
  suivants jusqu'à 1001. Deux garde-fous depuis la V20 : `oqsign sign` refuse un numéro à plus de 10 de la dernière
  version publiée qu'il connaît (`lastPublishedSeq` dans `cmd/oqsign/main.go`, à relever à chaque version), sauf avec
  `-allow-jump` ; une caméra refuse un saut de plus de 1000 sans le retenir. Les V17 à V19 n'ont pas ce second garde-fou.
- `min_seq` : plus petit `seq` installé pour qu'une mise à jour directe soit permise (0 : aucune exigence). Sert à
  imposer un passage par une version intermédiaire.
- `size` entre 1 000 000 et 24 000 000 octets (les bornes de `qp-update`).
- La signature porte sur `openqiara-claude-update-v1\n` suivi du fichier `update.json` **tel quel, octet pour octet** :
  ne jamais le rééditer à la main après la signature. La caméra le lit strictement : un seul objet JSON en UTF-8,
  les seules clés ci-dessus (casse exacte), chacune une fois, rien après. `version` : 1 à 64 caractères imprimables.

## La clé de signature

La clé **privée** est créée et gardée par le propriétaire du dépôt, sur son poste. Elle n'est jamais dans le dépôt, jamais
sur la caméra, jamais dans une conversation avec Claude, jamais en argument de ligne de commande.

```sh
go build -o oqsign ./cmd/oqsign                 # ou le binaire d'oqsign livré à part
./oqsign keygen -out ~/cles/openqiara-maj.oqkey # crée le fichier en 0600, sans jamais écraser un fichier existant
```

`keygen` n'affiche que la clé publique et son empreinte. Depuis la V20, il demande deux fois une **phrase secrète**
(12 caractères au moins, sans accent), qui chiffre la clé dans son fichier (scrypt, AES-256-GCM) ; `sign` et `pubkey` la
redemandent. Elle se tape au clavier, dans un terminal : jamais en argument, jamais par un tube. **Phrase perdue = clé
perdue** : la noter hors ligne, ailleurs que le fichier. `-no-passphrase` crée une clé en clair, pour les essais seulement.

**Protéger une clé créée avant la V20.** Elle est en clair dans son fichier ; elle signe encore, avec un avertissement.

```sh
./oqsign protect -key ~/cles/openqiara-maj.oqkey -out ~/cles/openqiara-maj-protegee.oqkey  # demande la phrase deux fois
./oqsign pubkey  -key ~/cles/openqiara-maj-protegee.oqkey                                  # même empreinte qu'avant
```

Ensuite seulement, supprimer l'ancien fichier **et toutes ses copies** (sauvegardes, clé USB, nuage) : c'est la même clé,
sans protection. La même commande change la phrase d'une clé déjà protégée. Un `oqsign` d'avant la V20 ne lit pas une clé
protégée (« format inattendu »).

À faire après la création d'une clé :

1. **Sauvegarder** le fichier de clé privée hors ligne (clé USB chiffrée, gestionnaire de mots de passe), **ailleurs
   que sur le poste de signature**. Une clé perdue ne peut plus rien publier : c'est le rôle de la clé de secours (plus bas).
2. Graver la clé **publique** : l'ajouter à `ProductionKeys` dans `internal/sigupdate/keys.go`, puis reconstruire.
   Avant de livrer une version : `SIGUPDATE_REQUIRE_PROD_KEY=1 go test ./internal/sigupdate` (échoue tant que la liste est vide).
3. **Rotation** : graver l'ancienne et la nouvelle clé ensemble dans une version, signer cette version avec l'ancienne,
   puis les suivantes avec la nouvelle, et retirer l'ancienne à la version d'après.
4. **Clé de secours** (gravée depuis la V20). Deux clés sont inscrites, l'une ou l'autre suffit :

   | Clé | Empreinte | Usage |
   |---|---|---|
   | principale | `5393667379ec8291` | signe toutes les versions |
   | de secours | `9113b4e61a129320` | à ranger hors ligne, ne sert que si la principale est perdue ou volée |

   Principale **perdue** : signer la version suivante avec la clé de secours, en y gravant une nouvelle clé de secours et
   en retirant la clé perdue. Les V17 à V19 ne connaissent que la principale : elles refusent une version signée par la clé
   de secours (`echec-signature`) et passent alors par la mise à niveau SSH.
5. **Clé compromise** : le dépôt seul ne suffit pas à nuire (il faut la clé), mais celui qui a la clé peut signer.
   Publier, signée par l'autre clé, une version qui ne grave plus la clé compromise : les V20 et suivantes l'installent
   seules, les plus anciennes par l'outil de mise à niveau. Une caméra qui ne l'a pas reçue reste exposée jusque-là.

`./oqsign pubkey -key <fichier>` réaffiche la clé publique ; `oqsign` refuse une clé privée lisible par d'autres
(Linux, macOS). Sous Windows, qui n'a pas de droits Unix, `oqsign.exe` ne peut pas le contrôler : placer le fichier dans
un dossier réservé à son propriétaire (propriétés > Sécurité) et ne pas le synchroniser avec un nuage.

## Publier une version signée

```sh
# 1. construire en donnant le seq (4e argument) : il est compilé dans le binaire (OQSEQ=20;)
sh scripts/build-arm.sh v20 2026-12-25 openqiarad-claude-v20 20
# 2. signer (le seq doit être celui du binaire ; oqsign refuse un fichier qui n'est pas un ELF ARM 32 bits)
./oqsign sign -key ~/cles/openqiara-maj.oqkey -in openqiarad-claude-v20 -version v0.1.0-rc.23-claude-v20 -seq 20 -outdir release/
# 3. contrôler ce qui sera publié
./oqsign verify -pub <clé publique> -manifest release/update.json -bin openqiarad-claude-v20
```

4. Créer la release GitHub **en brouillon**, y joindre les trois fichiers, puis la publier : une release n'est « latest »
   qu'une fois publiée, et la caméra ne doit jamais voir un manifeste sans son binaire. Une pré-version n'est pas « latest » :
   elle n'est pas proposée.
5. Seule la **dernière** release compte : les manifestes d'un autre canal doivent être joints à la dernière release aussi.
6. **Toute release publiée, sans exception, porte les trois fichiers** (`update.json`, `update.json.sig`, le binaire).
   « latest » désigne la dernière release publiée, quelle qu'elle soit : une release sans ces fichiers (un paquet
   Home Assistant seul, un outil) ferait lire un 404 à toutes les caméras, qui afficheraient « Dépôt injoignable ».
   Pour publier autre chose : le faire en **pré-version**, qui n'est jamais « latest ».
7. **Contrôle après publication** : relire les trois fichiers depuis l'adresse « latest » et les vérifier.

   ```sh
   B=https://github.com/<propriétaire>/<dépôt>/releases/latest/download
   curl -sSLO $B/update.json && curl -sSLO $B/update.json.sig && curl -sSLO $B/openqiarad-claude-v20
   ./oqsign verify -pub <clé publique> -manifest update.json -bin openqiarad-claude-v20
   ```
8. **Le binaire signé est celui du paquet** (`paquet/OpenQIARA-Claude-V20.zip`, fichier `camera/openqiarad-claude-v20`),
   reconstruit depuis le commit publié. Un `seq` n'est jamais porté par deux binaires différents : après publication,
   toute reconstruction qui change le binaire prend le `seq` suivant.

Retirer une version défectueuse : **publier un `seq` supérieur** avec le binaire corrigé (ou la version précédente
recompilée sous un nouveau `seq`). Supprimer une release n'efface rien sur les caméras qui l'ont déjà vue : un manifeste
plus ancien que le plus récent déjà vu est refusé (anti-retour-arrière).

## V19 : ce qui change

- **Numéro 19, même clé.** La V19 est signée avec la clé déjà gravée dans les V17 et V18, sous le `seq` 19 (décision
  du propriétaire, 24/12/2026). Aucun binaire portant le `seq` 19 n'a été publié avant elle : le numéro n'est donc pas
  réutilisé. Le manifeste garde ses 7 champs (`channel`, `seq`, `version`, `issued_at`, `asset`, `sha256`, `size`) :
  les V17 et V18 refusent tout champ qu'elles ne connaissent pas.
- **État « Désactivée ».** Coupée, la mise à jour s'affiche « Désactivée » dans Home Assistant, quel que soit le
  dernier résultat (avant : « À jour »). Tout changement de ses réglages par la page est noté au journal, avec
  l'adresse d'où il vient.
- **Horloge.** Tant que l'horloge n'est pas à l'heure, le résultat reste `echec-reseau` ; le message détaillé
  (`status.message`, et la page) dit que l'horloge n'est pas à l'heure, avec la date que la caméra croit.
- **Page.** L'onglet Configuration (« Avancé », « Mises à jour ») montre et règle la mise à jour signée. La page
  n'interroge plus GitHub pour le dépôt d'origine.
- **Script de démarrage.** La mise à jour signée ne remplace que le binaire. Le remplacement de `/data/boot.sh` par
  celui de la version en service est un réglage, `boot_script`, **coupé par défaut**
  (`config.DefaultBootScriptUpdate`). Raison : le script de la V19 n'a démarré aucune vraie caméra, et rien ne le
  remettrait en arrière seul. Coupé, rien n'est écrit sur `/data`. Activé (`PUT /api/v1/update/signed` avec
  `{"boot_script":true}`, ou la liste « Script de démarrage » de la page) : premier regard 15 minutes après le
  lancement, puis toutes les 30 minutes ; il faut QIARA Plus, la version validée et 1 Mio libre sur `/data` ; seul un
  script publié (V17, V18 ; V19 aussi depuis la V20) est remplacé, après écriture à côté, relecture et `bash -n` ; l'ancien est gardé
  (`/data/boot.sh.avant-v19`). Retour à la main : `cp /data/boot.sh.avant-v19 /data/boot.sh` ; il n'est alors plus
  remplacé (témoin `/data/boot.sh.pose-v19` ; le supprimer autorise de nouveau le remplacement).
- **Une version écartée l'est pour de bon sur cette caméra.** Un essai raté une fois, même pour une cause passagère
  (Wi-Fi coupé pendant l'essai, vidéo absente 5 minutes), note la version en échec : elle n'est plus proposée à cette
  caméra. Remède côté propriétaire : publier un `seq` supérieur. Côté utilisateur : mise à niveau par SSH.

## V20 : ce qui change

- **Une caméra souvent armée finit par se mettre à jour.** Avant, elle ne regardait que toutes les 12 h : armée à ces deux
  heures-là, elle restait « En attente » sans fin. Elle regarde maintenant toutes les 30 minutes tant qu'une version
  l'attend, et s'installe dans la demi-heure qui suit le désarmement. Un téléchargement ou une relance qui échoue n'est
  repris à ce rythme que trois fois pour une même version, puis à l'intervalle réglé. Le même résultat n'est écrit sur
  la carte et au journal qu'une fois par 6 heures ; `last_check`, lui, suit chaque regard. Ne vaut que pour les mises à
  jour **après** la V20 : c'est la V19 en service qui installe la V20, à son ancien rythme.
- **Clé de secours** et **phrase secrète** : voir « La clé de signature ».
- **Numéro invraisemblable** refusé, par `oqsign` puis par la caméra : voir `seq`.
- **Script de démarrage.** Celui de la V20 est le même que celui de la V19, et son remplacement reste **coupé par
  défaut**. Le témoin laissé par un remplacement (`/data/boot.sh.pose-v19`, dont le nom ne change plus) contient
  l'empreinte du script posé : si c'est bien celui en place, ou s'il est plus ancien que lui, la version suivante peut
  le remplacer. Un ancien script remis à la main reste, comme avant.

## Première installation et activation

La V16 ne sait pas se mettre à jour : **la V17 elle-même s'installe une fois à la main** (outil de mise à niveau
de la distribution, caméra désarmée), comme les versions précédentes. Ensuite, avec une clé gravée et QIARA Plus,
elle est active sans autre réglage (dépôt `Vins069/qiara-openqiara`, toutes les 12 h). Pour changer un réglage :

```sh
# authentification administrateur de l'interface ; « enabled »: true répond 409 tant qu'aucune clé n'est gravée ou
# que QIARA Plus manque ; « repo »: "" revient au dépôt de la distribution
curl -u admin -X PUT http://<caméra>/api/v1/update/signed -H 'Content-Type: application/json' \
     -d '{"repo":"<propriétaire>/<dépôt>","interval_hours":24}'
curl -u admin http://<caméra>/api/v1/update/signed        # état : dernier résultat, version vue, version en service
```

Couper : `{"enabled":false}` (toujours possible, gardé dans la configuration). Pris en compte à la vérification
suivante, sans redémarrage.

## Retour arrière

- **Automatique** : si la version signée ne passe pas l'essai, QIARA Plus revient à `good` ; si elle ne rend pas le
  flux vidéo, elle demande elle-même le retour (étape 9). Elle n'est pas réessayée.
- **Par Home Assistant** : les boutons de QIARA Plus (`update-rollback` pendant l'essai, `use-prev` après).
- **Couper la mise à jour signée** : `{"enabled":false}`.
- **Retirer la fonction** : réinstaller à la main une version antérieure ; l'option `signed_update` du fichier de
  configuration est ignorée par elle.

## Ce que les caméras voient (Home Assistant et MQTT)

Depuis la V19, deux entités s'ajoutent, publiées par le démon : « Page sans mot de passe » (problème quand aucun mot de
passe n'est réglé sur la page) et « Script de démarrage » (où en est `/data/boot.sh`). Le paquet
`home-assistant/packages/openqiara_claude_v19_alertes.yaml` notifie : mise à jour désactivée, aucune vérification
depuis 3 jours, horloge pas à l'heure, page sans mot de passe.

Quatre entités de diagnostic, **seulement une fois une clé gravée** : « Mise à jour signée » (dernier résultat : Désactivée,
À jour, En attente, Installation en essai, Installée, Retour arrière, Signature refusée, Version refusée, Dépôt injoignable,
Erreur), « Version signée en service » (`seq`), « Dernière version signée vue », « Dernière vérification ». Le détail
(`status.message`, `pending_seq`, `failed_seq`, `video_seq`) est dans `GET /api/v1/update/signed`. La mémoire est dans
`/data/qp/sigupdate.json` (une écriture par vérification, au plus une par 6 h tant que le résultat ne change pas, écrite puis synchronisée sur la carte). L'effacer fait
oublier le plus grand `seq` vu, les versions revenues en arrière ou quittées : à ne faire que pour réautoriser
sciemment une version écartée. Le paquet `home-assistant/packages/openqiara_claude_v17_mise_a_jour_signee.yaml`
notifie l'essai, l'installation, le retour arrière et les refus.

## Ce que ça ne couvre pas

- Pas d'expiration : un serveur qui sert l'ancien manifeste *le plus récent* (« gel ») empêche seulement les mises à jour ;
  il ne peut pas faire revenir en arrière (`seq` inférieur au plus récent vu refusé).
- La relance coupe le flux quelques secondes, alarme désarmée seulement. Elle n'attend pas qu'aucun client ne lise
  le flux : Frigate (ou un enregistreur) le lit en permanence, et l'attendre empêcherait toute mise à jour.
- Le contrôle du flux après la relance est fait par la version installée : il protège les mises à jour vers des
  versions qui le contiennent (V17 et suivantes). Cache fermé pendant tout l'essai, QIARA Plus valide la version
  sans constat vidéo ; le constat a lieu à l'ouverture suivante du cache (retour par `use-prev` si le flux manque).
- Un seul propriétaire, deux clés : qui détient l'une des deux, avec sa phrase secrète, peut signer.
- Il faut un accès HTTPS à `github.com` depuis la caméra (c'est déjà celui de l'OTA de l'amont), et une horloge
  réglée (NTP) : avant, les certificats sont refusés et la vérification échoue (`echec-reseau`).
- La livraison est construite avec **Go 1.26.12** (ligne `toolchain` du `go.mod`, contrôlée par
  `scripts/build-arm.sh` avec zig 0.17.0) : la 1.26.1 a des failles connues dans `crypto/x509`, `crypto/tls` et
  `net/http` atteignables par ce client HTTPS (rapport `govulncheck`). Passer aux versions correctives suivantes de
  Go 1.26 quand elles paraissent.
- État des essais sur caméra réelle : voir « État des essais » du README de la distribution.

## Dépannage

| Résultat | Sens |
|---|---|
| `pas-de-cle` | aucune clé gravée : fonction inerte |
| `desactivee` | coupée (`enabled` faux) |
| `echec-reseau` | dépôt injoignable, fichier absent (release sans `update.json`), réponse trop grosse, somme ou taille du binaire différentes de celles signées |
| `echec-signature` | signature absente, fausse, ou clé non gravée |
| `refusee` | manifeste bien signé mais invalide (champ hors règles), canal différent, `seq` plus ancien que le plus récent vu, `min_seq` non atteint, version déjà revenue en arrière ou quittée, numéro invraisemblable (plus de 1000 d'écart) |
| `attente` | alarme armée ou état inconnu, essai de QIARA Plus en cours, QIARA Plus absent ou incomplet, place insuffisante ou illisible, flux vidéo absent avec la version en service (cache ouvert), relance non faite par QIARA Plus (essai annulé), retour demandé faute de flux mais alarme armée |
| `installation` | version déposée chez QIARA Plus ; essai en cours |
| `installee` / `retour-arriere` | issue de l'essai, constatée au démarrage suivant ou à la vérification suivante ; `retour-arriere` aussi quand on est revenu à une version antérieure (bouton, réinstallation) ou quand la version installée n'a pas rendu le flux vidéo |

Journal : lignes « mise à jour signée » du journal d'openqiarad ; côté QIARA Plus : `qp-update status`.
