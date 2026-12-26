#!/usr/bin/env bash
# mettre-a-niveau.sh : passe une camera Qiara qui fait deja tourner OpenQiara a OpenQIARA Claude V20 et QIARA Plus v10,
# par SSH, sans demonter la carte. Les capteurs appaires, la configuration MQTT et les reglages restent.
#   ./mettre-a-niveau.sh [--configuration configuration.txt] [--camera 192.168.1.50] [--oui] [--essai] [--alarme-armee]
# L'alarme doit etre DESARMEE : la passerelle de l'alarme s'arrete une a deux minutes, et la camera redemarre une fois.
# Alarme armee, l'outil s'arrete sans rien ecrire (pour passer outre en connaissance de cause : --alarme-armee).
# Prerequis : la cle SSH de CLE_SSH_PUBLIQUE autorisee sur la camera (sa cle privee a cote, meme nom sans .pub).
# Deroulement :
#   1. controles en lecture seule (processeur, OpenQiara en marche lance par boot.sh, etat de l'alarme, place sur /data
#      et /media ; carte pleine a cause des anciens enregistrements de l'application Qiara : leur effacement est propose) ;
#   2. sauvegarde sur l'ordinateur de /data/openqiara.json, boot.sh et post_boot.sh (./sauvegarde-camera-<date>/) ;
#   3. depot du paquet dans /media/oqc, empreintes verifiees sur la camera ;
#   4. boot.sh remplace par celui de la distribution (le script precedent est garde sur la camera : /data/boot.sh.precedent,
#      et la toute premiere copie /data/boot.sh.avant-v16), bloc ajoute a post_boot.sh. Un boot.sh PERSONNEL (modifie, ou
#      pose par un autre outil) est garde : il n'est remplace que sur un « o » a une question a part, jamais avec --oui,
#      et sa copie reste alors sur la camera (/data/boot.sh.personnel-<empreinte>) ;
#   5. installer.sh lance sur la camera : V20, QIARA Plus, services du cloud, redemarrage, verification ;
#   6. suivi jusqu'au rapport final.
set -euo pipefail
ICI="$(cd "$(dirname "$0")" && pwd)"
. "$ICI/commun.sh"
CONF="$ICI/configuration.txt"; PAQUET="$ICI/camera"; OUI=0; ESSAI=0; CAM=""; ALARME_ARMEE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --configuration) option_valeur "$1" $# "${2:-}"; CONF=$2; shift 2;;
    --camera) option_valeur "$1" $# "${2:-}"; CAM=$2; shift 2;;
    --paquet) option_valeur "$1" $# "${2:-}"; PAQUET=$2; shift 2;;
    --oui) OUI=1; shift;;
    --essai) ESSAI=1; shift;;
    --alarme-armee) ALARME_ARMEE=1; shift;;
    -h|--aide) sed -n '2,16p' "$0" | sed 's/^# \{0,1\}//'; exit 0;;
    *) err "option inconnue : $1";;
  esac
done
msg "=== OpenQIARA Claude V20 : mise a niveau par SSH ==="
cfg_charger "$CONF"; cfg_verifier ssh
[ -n "$CAM" ] || CAM=$(cfg CAMERA_ADRESSE "")
[ -n "$CAM" ] || err "CAMERA_ADRESSE est vide (ou --camera <adresse>)"
[ -n "$CLE" ] || err "CLE_SSH_PUBLIQUE est vide"
PRIV=${CLE%.pub}; [ -f "$PRIV" ] || err "cle privee introuvable a cote de la cle publique : $PRIV"
paquet_verifier "$PAQUET"
# Cles d'hote de la camera : fichier dedie (premiere connexion acceptee, puis verifiee). Sur certaines installations,
# dropbear regenere ses cles a chaque demarrage (dans /tmp) : apres le redemarrage de fin d'installation, la nouvelle cle
# est acceptee une seule fois, avec un message (rien n'est envoye a la camera apres le redemarrage, on ne fait que lire).
KH="$ICI/.cles-hote-camera-$(printf '%s' "$CAM" | tr -c 'A-Za-z0-9.' '_')"
SSH_OPTS=(-i "$PRIV" -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=15 -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$KH" -o LogLevel=ERROR ${OQC_SSH_OPTS:-})
cam() { ssh "${SSH_OPTS[@]}" "root@$CAM" "$@"; }
# cam_sur : comme cam, en trois tentatives si la liaison tombe (code 255 de ssh). Pour ce qui peut etre rejoue sans risque.
cam_sur() {
  local i=1 r o
  while :; do
    r=0; o=$(cam "$@") || r=$?
    if [ "$r" != 255 ] || [ "$i" -ge 3 ]; then if [ -n "$o" ]; then printf '%s\n' "$o"; fi; return "$r"; fi
    i=$((i + 1)); info "liaison avec la camera coupee : nouvel essai" >&2; sleep 5
  done
}
envoyer() { # envoyer <fichier> <chemin sur la camera> : ecrit a cote puis renomme ; trois tentatives si la liaison tombe
  local i=1 r
  while :; do
    r=0; cam "cat > '$2.part' && mv -f '$2.part' '$2'" < "$1" || r=$?
    if [ "$r" != 255 ] || [ "$i" -ge 3 ]; then return "$r"; fi
    i=$((i + 1)); info "liaison avec la camera coupee : nouvel envoi de $(basename "$2")" >&2; sleep 5
  done
}
# Arret inattendu (liaison perdue, Ctrl-C, disque plein...) : dire a quelle etape, ce qui a ete change, et quoi faire (S-06).
# ETAPE est vide tant que chaque arret a son propre message ; ACQUIS dit ce qui a deja ete fait. SUIVI=1 : l'installation est
# lancee, l'outil ne fait plus que regarder. Un arret voulu (Ctrl-C, fenetre fermee) est toujours dit, meme sans etape (R5-06).
ETAPE=""; SUIVI=0; ACQUIS="rien n'a ete ecrit sur la camera"; TMP=""
fin() {
  local r=$?
  signaux_ignorer; set +e   # fenetre fermee : l'affichage echoue, sans changer le code rendu
  if [ -n "$TMP" ]; then rm -rf "$TMP"; fi
  if [ "$INTERROMPU" = 1 ]; then
    printf '\nERREUR : arret demande (Ctrl-C ou fenetre fermee)' >&2
    if [ "$SUIVI" = 1 ]; then printf " pendant le suivi. L'installation, elle, continue seule sur la camera, qui redemarrera une fois : ne pas la debrancher. Pour savoir ou elle en est : ssh root@%s sh /media/oqc/installer.sh etat\n" "$CAM" >&2
    elif [ -n "$ETAPE" ]; then printf " pendant l'etape « %s » : %s. Relancer cet outil quand vous voulez : il reprend tout seul.\n" "$ETAPE" "$ACQUIS" >&2
    else printf ' : %s.\n' "$ACQUIS" >&2; fi
  elif [ "$r" != 0 ] && [ -n "$ETAPE" ] && [ -z "${ERR_DITE:-}" ]; then
    if [ "$r" = 255 ]; then printf 'ERREUR : la liaison avec la camera a ete perdue' >&2; else printf 'ERREUR : arret inattendu (code %s)' "$r" >&2; fi
    printf " pendant l'etape « %s » : %s. Verifier que la camera est allumee et joignable, puis relancer cet outil : il reprend tout seul.\n" "$ETAPE" "$ACQUIS" >&2
  fi
}
trap fin EXIT; signaux_attraper

# ---------------------------------------------------------------- 1. controles
if ! o=$(cam true 2>&1); then
  if printf '%s' "$o" | grep -q 'HOST IDENTIFICATION HAS CHANGED'; then
    err "la cle d'hote SSH de $CAM a change depuis le dernier passage (camera reinstallee, ou cles regenerees a chaque demarrage) ; si c'est bien votre camera, effacer $KH puis relancer"
  fi
  err "connexion SSH a root@$CAM impossible avec $PRIV : $(printf '%s' "$o" | tail -n 1)"
fi
rm -f "$KH.renouvelee"; ok "connexion SSH a $CAM"
R=$(cam 'uname -m; [ -f /data/boot.sh ] && echo boot=1 || echo boot=0; [ -f /data/openqiara.json ] && echo conf=1 || echo conf=0
  p=; for d in /proc/[0-9]*; do [ "$(cat $d/comm 2>/dev/null)" = openqiarad ] && p=${d#/proc/} && break; done; echo "pid=$p"
  [ -n "$p" ] && pp=$(awk "/^PPid:/{print \$2}" /proc/$p/status) && tr "\0" " " < /proc/$pp/cmdline | grep -q boot.sh && echo boucle=1 || echo boucle=0
  [ "$(head -c 2 /data/openqiarad 2>/dev/null)" = "#!" ] && echo qp=1 || echo qp=0
  df -k /data | awk "NR==2{print \"data=\" \$4}"; df -k /media | awk "NR==2{print \"media=\" \$4}"
  # taille de /media/720p, en 60 s au plus. La camera n a pas la commande « timeout » : la mesure tourne en arriere-plan
  # et on guette son resultat (« du -s » n ecrit sa ligne qu a la fin). Trop longue : elle est arretee, « v720=long ».
  if [ -d /media/720p ] && [ ! -L /media/720p ]; then
    f=/tmp/oqc-720p.$$; rm -f $f; du -sk /media/720p > $f 2>/dev/null & dp=$!; i=0
    while [ ! -s $f ] && [ -d /proc/$dp ] && [ $i -lt 60 ]; do sleep 1; i=$((i + 1)); done
    if [ -s $f ]; then awk "{print \"v720=\" \$1}" $f; elif [ -d /proc/$dp ] && [ $i -ge 60 ]; then kill $dp 2>/dev/null; echo v720=long; fi
    rm -f $f
  fi
  if [ -r /data/openqiara_alarm.json ]; then echo "alarme=$(tr -d "\n" < /data/openqiara_alarm.json)"; fi
  echo "bootsha=$(sha256sum /data/boot.sh 2>/dev/null | cut -d" " -f1)"; grep -q post_boot.sh /data/boot.sh 2>/dev/null && echo postboot=1 || echo postboot=0
  # une installation est « en cours » si un installeur tourne vraiment ; A-INSTALLER seul dit qu elle n est pas finie (S-03)
  l=$(cat /tmp/oqc-installer.lock/pid 2>/dev/null); if [ -n "$l" ] && tr "\0" " " < /proc/$l/cmdline 2>/dev/null | grep -q installer.sh; then echo encours=1; else echo encours=0; fi
  [ -e /media/oqc/A-INSTALLER ] && echo reste=1 || echo reste=0
  echo "etatinst=$(head -n 1 /media/oqc/etat 2>/dev/null)"') || err "la liaison avec la camera a ete perdue pendant les controles : rien n'a ete ecrit. Verifier que la camera est allumee et joignable, puis relancer"
val() { printf '%s\n' "$R" | sed -n "s/^$1=//p" | head -n 1; }
# etat_dans : « state » d'un texte JSON (fichier d'etat de l'alarme, ou reponse de la page) ; « previous_state » ne compte pas
etat_dans() { printf '%s' "$1" | sed -n 's/.*"state"[[:space:]]*:[[:space:]]*"\([a-z_]*\)".*/\1/p' | head -n 1; }
# alarme_lire : pose ALARME (disarmed, armed_away, armed_night, armed_home, arming, pending, triggered, ou inconnu).
# Alarme integree a la camera : son fichier d'etat, relu a l'instant ; un etat arme y est cru. Fichier vide ou « disarmed »,
# ou alarme geree par Home Assistant (mode alarmo, rien sur la carte) : la page de la camera est demandee aussi, et sa
# reponse l'emporte. Elle seule connait le mode en service : un mode change dans les reglages n'agit qu'au redemarrage
# (PRE-01). Limite : une page protegee par mot de passe ne repond pas a cet outil ; en mode alarmo l'etat est alors
# inconnu, et un mode change et pas encore en service n'est pas vu.
alarme_lire() {
  local e="" p=""
  if ! printf '%s' "$JSON" | grep -oE '"alarm"[[:space:]]*:[[:space:]]*\{[^}]*\}' | grep -qE '"mode"[[:space:]]*:[[:space:]]*"alarmo"'; then e=$(etat_dans "$1"); fi
  case "$e" in ''|disarmed)
    if command -v curl >/dev/null 2>&1; then p=$(etat_dans "$(curl -s -m 5 "http://$CAM/api/v1/alarm" 2>/dev/null || true)"); fi
    e=${p:-$e};;
  esac
  ALARME=${e:-inconnu}
}
alarme_armee() { case "$ALARME" in disarmed|inconnu|illisible) return 1;; *) return 0;; esac; }
alarme_controler() {
  alarme_lire "$(val alarme)"
  if [ "$ALARME" = disarmed ]; then ok "alarme desarmee"
  elif [ "$ALARME" = inconnu ]; then info "etat de l'alarme inconnu (alarme geree par Home Assistant avec une page protegee par mot de passe, ou jamais utilisee) : a verifier par vous-meme, elle doit etre desarmee"
  elif [ "$ALARME_ARMEE" = 1 ]; then info "ATTENTION : l'alarme n'est pas desarmee (etat : $ALARME) ; on continue parce que --alarme-armee est donne"
  else
    err "l'alarme n'est pas desarmee (etat : $ALARME). La mise a niveau arrete la passerelle de l'alarme une a deux minutes puis redemarre la camera : pendant ce temps, un capteur qui s'ouvre n'est pas vu. Desarmez l'alarme, puis relancez. Rien n'a ete ecrit. (Pour passer outre en connaissance de cause : --alarme-armee.)"
  fi
}
# menage_tout_de_suite : efface /media/720p maintenant, avec les memes gardes que l'installeur de la camera (vrai
# dossier, service hls arrete), puis remesure la place. Appele seulement avec l'accord donne a menage_demander.
menage_tout_de_suite() {
  local m
  m=$(cam 'd=/media/720p
    if [ ! -d $d ] || [ -L $d ]; then echo menage=absent
    elif pidof hls >/dev/null 2>&1; then echo menage=hls
    else find $d -mindepth 1 -maxdepth 1 -exec rm -rf {} \; 2>/dev/null; sync
      if [ -z "$(ls -A $d 2>/dev/null)" ]; then echo menage=fait; else echo menage=incomplet; fi
    fi
    df -k /media | awk "NR==2{print \"media=\" \$4}"') || err "connexion a la camera perdue pendant l'effacement des anciens enregistrements : relancer l'outil"
  R=$(printf '%s\n' "$R" | grep -v '^media='; printf '%s\n' "$m")
  MENAGE_720P=non   # fait (ou impossible) ici : il n'est pas redemande a la camera
  case "$(val menage)" in
    fait) ok "anciens enregistrements effaces : /media a maintenant $(val media) Kio libres";;
    hls)  err "les anciens enregistrements n'ont PAS ete effaces : le service d'enregistrement de l'application Qiara (hls) tourne encore sur la camera. Redemarrer la camera, puis relancer. Rien d'autre n'a ete modifie.";;
    *)    info "les anciens enregistrements n'ont ete effaces qu'en partie (ou le dossier a change)";;
  esac
  [ "$(val media)" -ge 60000 ] || err "/media : $(val media) Kio libres apres l'effacement, 60000 necessaires. Liberer de la place sur la carte (LISEZ-MOI.md, « Carte presque pleine »). Rien d'autre n'a ete modifie."
}
# configuration en service (lue, jamais modifiee ici) : HomeKit actif et codec deja choisi
JSON=$(cam_sur 'tr -d "\n" < /data/openqiara.json 2>/dev/null' || true)
HK_ACTIF=0; printf '%s' "$JSON" | grep -oE '"homekit"[[:space:]]*:[[:space:]]*\{[^}]*\}' | grep -qE '"enabled"[[:space:]]*:[[:space:]]*true' && HK_ACTIF=1
CODEC_CAM=$(printf '%s' "$JSON" | grep -oE '"video"[[:space:]]*:[[:space:]]*\{[^}]*\}' | grep -oE '"codec"[[:space:]]*:[[:space:]]*"[^"]*"' | sed 's/.*"\([^"]*\)"$/\1/' || true)
DEJA_DEFAUTS=$(cam_sur '[ -e /data/openqiara-defauts.json.applique ] && echo 1 || echo 0' 2>/dev/null || echo 0)
[ "$(printf '%s\n' "$R" | head -n 1)" = armv7l ] || err "la machine $CAM n'est pas une camera Qiara (processeur $(printf '%s\n' "$R" | head -n 1))"
[ "$(val boot)" = 1 ] && [ "$(val conf)" = 1 ] || err "/data/boot.sh ou /data/openqiara.json absent : OpenQiara n'est pas installe ; preparer la carte SD (preparer-carte-sd.sh)"
[ -n "$JSON" ] || err "la configuration de la camera (/data/openqiara.json) n'a pas pu etre lue : rien n'a ete ecrit. Verifier que la camera est joignable, puis relancer"
[ -n "$(val pid)" ] || err "OpenQiara ne tourne pas sur la camera"
[ "$(val boucle)" = 1 ] || [ "$(val qp)" = 1 ] || err "OpenQiara n'est pas lance par la boucle de /data/boot.sh : installation non standard, mise a niveau automatique impossible"
if [ "$(val encours)" = 1 ] && [ "$(val etatinst)" = attente-desarmement ]; then
  err "rien a refaire : l'installation est deja faite, la camera attend seulement que l'alarme soit desarmee pour redemarrer. Desarmez l'alarme : elle redemarrera seule dans la minute. Sans cela, elle redemarrera au bout de 24 h, meme armee. Rapport ensuite : ssh root@$CAM sh /media/oqc/installer.sh etat"
fi
[ "$(val encours)" = 0 ] || err "une installation est en cours sur la camera (etat : $(val etatinst)). Attendre qu'elle se termine (20 min en general), puis relancer si besoin. Pour la suivre : ssh root@$CAM sh /media/oqc/installer.sh etat"
if [ "$(val reste)" = 1 ]; then info "une installation precedente ne s'est pas terminee (etat : $(val etatinst)). Elle est reprise depuis le debut"; fi
if [ "$HK_ACTIF" = 1 ] && [ "$CODEC" = h265 ] && [ -z "$CODEC_CAM" ]; then
  err "HomeKit est actif sur cette camera et n'accepte que le H.264 : mettre CODEC=h264 dans la configuration (ou couper HomeKit dans l'interface web de la camera), puis relancer"
fi
[ "$HK_ACTIF" = 1 ] && [ -n "$CODEC_CAM" ] && [ "$CODEC_CAM" != h264 ] && info "HomeKit est actif mais la camera est reglee en $CODEC_CAM : la camera HomeKit restera inactive tant que le codec n'est pas h264"
[ -n "$CODEC_CAM" ] && [ "$CODEC_CAM" != "$CODEC" ] && info "codec deja choisi sur la camera ($CODEC_CAM) : il est garde (CODEC=$CODEC ne s'applique qu'a une camera sans choix ; pour changer : sh /media/oqc/reglage.sh codec $CODEC)"
[ "$DEJA_DEFAUTS" = 1 ] && info "reglages video deja installes une premiere fois : ceux de la configuration ne sont pas reappliques (pour en changer : sh /media/oqc/reglage.sh, voir LISEZ-MOI)"
ok "camera sous OpenQiara (pid $(val pid)), QIARA Plus $( [ "$(val qp)" = 1 ] && echo deja installe || echo absent), place : /data $(val data) Kio, /media $(val media) Kio"
# script de demarrage : reconnu a son empreinte. Personnel, il est garde ; le dire avant toute question (S-05)
BOOT_CHOIX=garder; BOOT_COPIE="/data/boot.sh.personnel-$(val bootsha | cut -c1-12)"
if [ "$(val bootsha)" = "$(sha256_de "$PAQUET/boot.sh")" ]; then BOOT_CHOIX=connu; ok "script de demarrage (/data/boot.sh) : deja celui de la V20 (le meme que celui de la V19)"
elif BOOT_V=$(boot_version "$(val bootsha)"); then BOOT_CHOIX=connu; info "script de demarrage (/data/boot.sh) : celui de la $BOOT_V, il sera remplace par celui de la V20 (copie gardee sur la camera : /data/boot.sh.precedent)"
else
  info "votre script de demarrage (/data/boot.sh) est personnel : vous l'avez modifie, ou il vient d'un autre outil. Il sera GARDE tel quel, sauf si vous demandez son remplacement a la question posee pour lui (jamais avec --oui)"
fi
# etat de l'alarme, avant d'ecrire quoi que ce soit (la mise a jour signee, elle aussi, ne fait rien alarme armee)
alarme_controler
# anciens enregistrements de l'application Qiara : signales des 50 Mio ; « v720=long » : mesure abandonnee apres 60 s
V720=$(val v720); V720_DIT=""
case "$V720" in long) V720=0; V720_DIT="taille non mesuree (mesure trop longue : il y a beaucoup de fichiers)";; ''|*[!0-9]*) V720=0;; esac
[ "$V720" -ge 50000 ] && V720_DIT="$((V720 / 1024)) Mio"
# place sur /media : 60000 Kio pour le paquet. Si elle manque et que les anciens enregistrements occupent la carte, on
# ne refuse plus sans rien proposer : leur effacement est propose d'abord (jamais avec --oui ni en essai a blanc).
MANQUE=""
if [ "${OQC_SANS_CONTROLE_PLACE:-0}" != 1 ] && [ "$(val media)" -lt 60000 ]; then MANQUE="/media : $(val media) Kio libres, 60000 necessaires"; fi
if [ -n "$MANQUE" ] && [ -z "$V720_DIT" ]; then
  err "$MANQUE. Liberer de la place sur la carte, puis relancer (LISEZ-MOI.md, « Carte presque pleine »). Rien n'a ete ecrit."
fi
MENAGE_720P=non
if [ "$ESSAI" = 1 ]; then
  [ -n "$V720_DIT" ] && menage_demander "$V720_DIT"   # essai a blanc : signales, sans question
  if [ -n "$MANQUE" ]; then
    info "$MANQUE : sans --essai, l'outil proposera d'effacer ces anciens enregistrements pour faire la place"
    msg "=== essai : place insuffisante sur la carte (voir ci-dessus), rien n'a ete ecrit ==="; exit 1
  fi
  msg "=== essai : controles reussis, rien n'a ete ecrit ==="; exit 0
fi
if [ -n "$MANQUE" ] && [ "$OUI" = 1 ]; then
  err "$MANQUE. Les anciens enregistrements de l'application Qiara ($V720_DIT) peuvent etre effaces pour faire la place, mais jamais sans votre accord : relancer sans --oui. Rien n'a ete ecrit."
fi
if [ "$OUI" = 1 ] && [ "$ALARME" = inconnu ] && [ "$ALARME_ARMEE" != 1 ]; then
  err "l'etat de l'alarme n'a pas pu etre lu, et avec --oui personne ne peut confirmer qu'elle est desarmee. Verifier l'alarme, puis relancer sans --oui. Rien n'a ete ecrit. (Pour passer outre en connaissance de cause : --alarme-armee.)"
fi
if [ "$OUI" != 1 ]; then
  if [ "$ALARME" = inconnu ]; then printf "L'etat de l'alarme n'a pas pu etre lu : verifiez qu'elle est DESARMEE.\n"; fi
  demander "Mettre la camera $CAM a niveau ? Elle redemarrera une fois ; l'alarme doit rester desarmee pendant l'operation (10 a 20 min). [o/N] "
  case "$REPONSE" in [oOyY]*) ;; *) msg "abandon, rien n'a ete ecrit"; exit 1;; esac
  if [ "$BOOT_CHOIX" = garder ]; then
    msg ""
    msg "Votre script de demarrage (/data/boot.sh) n'est pas un script d'OpenQIARA Claude."
    msg "  - Vous l'avez modifie vous-meme : repondez n. Il reste tel quel. Les reglages video de ce paquet ne s'appliquent"
    msg "    alors que si votre script en tient compte."
    msg "  - Vous ne l'avez jamais modifie (il vient de l'outil d'origine d'OpenQiara) : repondez o."
    msg "Si vous repondez o, /data/boot.sh est remplace par le script de la V20. Le votre est garde :"
    msg "  - sur la camera : $BOOT_COPIE"
    msg "  - sur cet ordinateur : boot.sh, dans le dossier sauvegarde-camera-<date>"
    printf 'Remplacer votre script de demarrage ? [o/N] '; read -r REPONSE || msg ""
    case "$REPONSE" in [oOyY]*) BOOT_CHOIX=personnel; ok "il sera remplace, et sa copie gardee";; *) ok "il est garde tel quel";; esac
  fi
fi
if [ -n "$MANQUE" ]; then info "$MANQUE : sans l'effacement des anciens enregistrements, la mise a niveau ne peut pas se faire"; fi
[ -n "$V720_DIT" ] && menage_demander "$V720_DIT" ${MANQUE:+maintenant}
if [ -n "$MANQUE" ]; then
  [ "$MENAGE_720P" = oui ] || err "$MANQUE, et les anciens enregistrements sont gardes : la mise a niveau ne peut pas se faire. Rien n'a ete ecrit."
  ACQUIS="l'effacement des anciens enregistrements est peut-etre fait, en tout ou en partie ; rien d'autre n'a ete modifie"
  menage_tout_de_suite   # le paquet a besoin de cette place : le menage ne peut pas attendre l'installeur
  ACQUIS="les anciens enregistrements ont ete effaces ; rien d'autre n'a ete modifie"
fi

# ---------------------------------------------------------------- 2. sauvegarde
ETAPE="sauvegarde sur cet ordinateur"
SAUV="$PWD/sauvegarde-camera-$(date +%Y%m%d-%H%M%S)"
( umask 077; mkdir -p "$SAUV" )   # openqiara.json contient le mot de passe MQTT
# sauver <nom> : copie de /data/<nom>, comparee par empreinte a l'original (S-07) ; un fichier absent de la camera est dit
sauver() {
  local f=$1 i w
  for i in 1 2 3; do   # openqiara.json peut changer entre les deux lectures : on recommence
    w=$(cam_sur "if [ -e /data/$f ]; then sha256sum /data/$f | cut -d' ' -f1; else echo absent; fi")
    if [ "$w" = absent ]; then info "/data/$f n'existe pas sur la camera : rien a sauvegarder pour lui"; return 0; fi
    ( umask 077; cam "cat /data/$f" > "$SAUV/$f" ) || true
    if [ "$(sha256_de "$SAUV/$f")" = "$w" ]; then return 0; fi
    sleep 2
  done
  err "la copie de /data/$f sur cet ordinateur est vide ou differente de l'original : $ACQUIS. Verifier la place libre sur cet ordinateur et la liaison avec la camera, puis relancer"
}
for f in openqiara.json boot.sh post_boot.sh; do sauver "$f"; done
chmod 600 "$SAUV/openqiara.json"
ok "sauvegarde relue : $SAUV (openqiara.json contient le mot de passe MQTT : a garder pour soi)"

# ---------------------------------------------------------------- 3. paquet dans /media/oqc
TMP=$(mktemp -d)
fichier_defauts "$TMP/openqiara-defauts.json"; fichier_installation "$TMP/installation.conf"
for f in openqiarad-claude-v20 openqiarad-claude-v20-compact; do printf '%s  %s\n' "$(sha256_de "$PAQUET/$f")" "$f" > "$TMP/$f.sha256"; done
ETAPE="envoi du paquet"; ACQUIS="le paquet est peut-etre depose en partie dans /media/oqc, la camera continue de tourner sur sa version actuelle"
cam_sur 'mkdir -p /media/oqc/sauvegarde'
for f in openqiarad-claude-v20 openqiarad-claude-v20-compact qp-setup.sh installer.sh services-cloud.sh reglage.sh boot.sh; do envoyer "$PAQUET/$f" "/media/oqc/$f"; done
for f in openqiarad-claude-v20.sha256 openqiarad-claude-v20-compact.sha256 openqiara-defauts.json installation.conf; do envoyer "$TMP/$f" "/media/oqc/$f"; done
for f in openqiarad-claude-v20 openqiarad-claude-v20-compact qp-setup.sh installer.sh services-cloud.sh reglage.sh boot.sh; do
  e=$(cam_sur "sha256sum /media/oqc/$f")
  [ "${e%% *}" = "$(sha256_de "$PAQUET/$f")" ] || err "/media/oqc/$f abime pendant l'envoi ; la camera continue de tourner sur sa version actuelle. Relancer cet outil"
done
cam_sur 'chmod 755 /media/oqc/*.sh /media/oqc/openqiarad-claude-v20 /media/oqc/openqiarad-claude-v20-compact'
ok "paquet depose dans /media/oqc, empreintes verifiees sur la camera"

# ---------------------------------------------------------------- 4. boot.sh et post_boot.sh
ETAPE="script de demarrage"
bloc_post_boot > "$TMP/post_boot-bloc.txt"; envoyer "$TMP/post_boot-bloc.txt" /media/oqc/post_boot-bloc.txt
# le script joue sur la camera est dans commun.sh (script_etape4) ; ses lignes « ECHEC » sont affichees telles quelles
ACQUIS="le script de demarrage est entier (l'ancien ou le nouveau), l'installation n'est pas lancee, la camera continue de tourner sur sa version actuelle"
r=0; cam_sur "$(script_etape4 "$BOOT_CHOIX" "$(val bootsha)")" > "$TMP/etape4.txt" || r=$?
sed '/^ECHEC/!s/^/  ok    /' "$TMP/etape4.txt"
[ "$r" != 255 ] || exit 255   # liaison perdue : message de « fin »
[ "$r" = 0 ] || err "boot.sh ou post_boot.sh n'a pas pu etre mis a jour (voir la ligne ECHEC ci-dessus) : l'ancien reste en service, l'installation n'est pas lancee (sauvegarde sur cet ordinateur : $SAUV)"

# ---------------------------------------------------------------- 5. installation sur la camera
ETAPE="lancement de l'installation"; ACQUIS="le paquet est depose sur la camera, l'installation n'est pas lancee, la camera continue de tourner sur sa version actuelle"
# dernier regard sur l'alarme : elle a pu etre armee pendant les etapes 2 a 4 (une a deux minutes)
ALARME_AVANT=$ALARME
if A=$(cam_sur 'if [ -r /data/openqiara_alarm.json ]; then tr -d "\n" < /data/openqiara_alarm.json; fi'); then alarme_lire "$A"; else ALARME=illisible; fi
if alarme_armee && [ "$ALARME_ARMEE" != 1 ]; then
  err "l'alarme a ete armee entre-temps (etat : $ALARME) : l'installation n'est PAS lancee, la camera continue de tourner sur sa version actuelle. Le paquet est depose sur la camera ; desarmez l'alarme, puis relancer l'outil pour finir."
fi
# desarmee au debut et illisible ici (S-08) : on ne sait plus, donc rien n'est lance. Inconnue depuis le debut : l'utilisateur
# a deja ete prevenu de verifier lui-meme, et a donne son accord.
if [ "$ALARME_ARMEE" != 1 ] && [ "$ALARME" != disarmed ] && { [ "$ALARME" = illisible ] || [ "$ALARME_AVANT" != inconnu ]; }; then
  err "l'etat de l'alarme n'a pas pu etre relu juste avant l'installation : elle n'est PAS lancee, la camera continue de tourner sur sa version actuelle. Le paquet est depose sur la camera ; verifier que la camera est joignable et l'alarme desarmee, puis relancer l'outil pour finir."
fi
if [ "$ALARME" = disarmed ]; then ok "alarme relue juste avant l'installation : desarmee"; fi
ACQUIS="l'installation est peut-etre partie, et peut-etre pas"
cam ': > /media/oqc/A-INSTALLER; rm -f /media/oqc/A-VERIFIER /media/oqc/essais-installation /media/oqc/rapport.txt /media/oqc/etat; sync; ( setsid nohup sh /media/oqc/installer.sh auto >/dev/null 2>&1 < /dev/null & )' \
  || exit 255
ETAPE=""; SUIVI=1
ok "installation lancee sur la camera (journal : /media/oqc/installation.log)"

# ---------------------------------------------------------------- 6. suivi
msg "suivi (10 a 20 min ; la camera redemarre une fois) :"
lire_etat() { # etat de l'installation ; accepte une fois une nouvelle cle d'hote apres le redemarrage
  local o
  o=$(cam 'cat /media/oqc/etat 2>/dev/null || echo "(installation en preparation)"' 2>&1) && { printf '%s' "$o"; return; }
  if printf '%s' "$o" | grep -q 'HOST IDENTIFICATION HAS CHANGED' && [ ! -e "$KH.renouvelee" ] && [ "${vu_redemarrage:-0}" = 1 ]; then
    : > "$KH.renouvelee"; rm -f "$KH"
    info "la cle d'hote SSH de la camera a change au redemarrage (cles regenerees a chaque demarrage sur cette camera) : nouvelle cle acceptee" >&2
    o=$(cam 'cat /media/oqc/etat 2>/dev/null || echo "(installation en preparation)"' 2>&1) && { printf '%s' "$o"; return; }
  fi
  printf '%s' "(camera injoignable : redemarrage en cours ?)"
}
# un script personnel qui n'appelle pas post_boot.sh ne lance pas la verification finale : l'outil la lance, une fois, quand
# la camera repond de nouveau apres son redemarrage
VERIF_A_LANCER=0; COUPURE=0; if [ "$BOOT_CHOIX" = garder ] && [ "$(val postboot)" != 1 ]; then VERIF_A_LANCER=1; fi
dernier=""; t0=$(date +%s); limite=$(( t0 + ${OQC_SUIVI_MAX:-2400} ))
while [ "$(date +%s)" -lt "$limite" ]; do
  e=$(lire_etat)
  case "$e" in redemarrage|*injoignable*) vu_redemarrage=1;; esac
  case "$e" in *injoignable*) COUPURE=1;;
    redemarrage) if [ "$VERIF_A_LANCER$COUPURE" = 11 ] && cam '( setsid nohup sh /media/oqc/installer.sh verifier >/dev/null 2>&1 < /dev/null & )' 2>/dev/null; then
      VERIF_A_LANCER=0; info "verification finale lancee par l'outil (votre script de demarrage ne la lance pas)"; fi;; esac
  [ "$e" != "$dernier" ] && { info "$(( $(date +%s) - t0 )) s : $e"; dernier=$e
    if [ "$e" = attente-desarmement ]; then info "l'installation est faite ; pour redemarrer, la camera attend que l'alarme soit desarmee. Desarmez-la des que vous le pouvez : au bout de 24 h, la camera redemarrera meme armee."; fi; }
  case "$e" in termine*) break;; echec*) break;; esac
  sleep 15
done
msg ""
cam 'cat /media/oqc/rapport.txt 2>/dev/null || tail -n 30 /media/oqc/installation.log' || msg "camera injoignable : relancer plus tard « ssh root@$CAM sh /media/oqc/installer.sh etat »"
case "$dernier" in termine) msg "=== mise a niveau terminee ===";;
  attente-desarmement) msg "=== installation faite : la camera redemarrera seule quand l'alarme sera desarmee, ou au bout de 24 h meme armee. Rapport ensuite : ssh root@$CAM sh /media/oqc/installer.sh etat ===";;
  *) msg "=== mise a niveau : etat « $dernier » (voir ci-dessus) ==="; msg "Vous pouvez relancer cet outil : il dit ou en est la camera, et reprend l'installation si elle s'est arretee."; exit 1;; esac
