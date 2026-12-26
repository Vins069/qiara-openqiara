#!/bin/sh
# installer.sh : termine sur la camera l'installation d'OpenQIARA Claude V20 et de QIARA Plus v10.
# Lance par le bloc « openqiara-claude » de /data/post_boot.sh, a la fin de chaque demarrage, tant que
# /media/oqc/A-INSTALLER ou /media/oqc/A-VERIFIER existe. Le meme programme sert aux deux chemins :
#   - carte SD preparee hors ligne (preparer-carte-sd.sh) : /data/openqiarad est deja OpenQIARA Claude V20 ;
#   - mise a niveau par SSH d'une camera sous OpenQiara (mettre-a-niveau.sh) : le binaire en service est remplace.
# Etapes (chacune journalisee dans /media/oqc/installation.log, l'avancement dans /media/oqc/etat) :
#   1. attente d'un demarrage complet (OpenQiara en marche depuis au moins 60 s) ;
#   2. OpenQIARA Claude V20 en service (empreinte verifiee), reglages par defaut fusionnes par OpenQiara au demarrage ;
#      /data ne fait que 20 Mio : la version compacte (UPX) y est posee, elle devient le secours « factory » ;
#   3. QIARA Plus v10 (qp-setup.sh install --yes : controles, essai a blanc, retour arriere automatique si echec), puis
#      la version complete mise en essai dans l'emplacement new (sur /media) et validee par le surveillant ;
#   4. services du cloud Qiara neutralises a la source (si demande), copie de securite et retour possibles ;
#   5. redemarrage, une fois l'alarme desarmee (pour que boot.sh relance hlcamd avec le codec, le debit et l'image cle choisis) ;
#   6. apres ce redemarrage : verification et rapport (/media/oqc/rapport.txt).
# Usage manuel : sh /media/oqc/installer.sh [etat|verifier]
OQC=${OQC:-/media/oqc}
DATA=${OQC_DATA:-/data}
LOG=$OQC/installation.log
ETAT=$OQC/etat
CONF=$OQC/installation.conf
APP=$DATA/openqiarad
V20=$OQC/openqiarad-claude-v20            # binaire complet : celui qui tourne, depuis /media (emplacement good de QIARA Plus)
V20C=$OQC/openqiarad-claude-v20-compact   # meme version compressee (UPX, 4 Mio) : celle de /data (emplacement factory, secours)
LOCK=/tmp/oqc-installer.lock
# temoin pose quand l'installeur vient de remplacer le binaire d'une camera sans QIARA Plus, retire des que V20 tient en
# marche. Tant qu'il existe, un echec ou un redemarrage inattendu fait remettre le binaire d'origine (restore_binary).
ESSAI_SWAP=$OQC/sauvegarde/remplacement-en-cours
# nombre d'installations en echec depuis le dernier lancement par l'outil : au 3e, elle n'est plus rejouee au demarrage
ESSAIS=$OQC/essais-installation
REBOOT_CMD=${OQC_REBOOT:-reboot}
WAIT_MAX=${OQC_WAIT_MAX:-900}

log() { echo "$(date '+%Y-%m-%d %H:%M:%S') $*" >> "$LOG"; echo "$*"; }
etat() { echo "$*" > "$ETAT.tmp" && mv -f "$ETAT.tmp" "$ETAT"; log "== etat : $*"; }
sha_of() { sha256sum "$1" 2>/dev/null | cut -d' ' -f1; }
free_kb() { df -k "$1" 2>/dev/null | awk 'NR==2 && $4 ~ /^[0-9]+$/ {print $4}'; }
app_pid() { for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = openqiarad ] && { echo "${p#/proc/}"; return 0; }; done; return 1; }
is_launcher() { [ "$(head -c 2 "$APP" 2>/dev/null)" = '#!' ]; }
uptime_s() { read -r u _r < /proc/uptime; echo "${u%%.*}"; }
conf() { # conf NOM defaut : valeur de installation.conf (lignes NOM=valeur, lues, jamais executees)
  v=$(sed -n "s/^$1=//p" "$CONF" 2>/dev/null | tail -n 1 | tr -d '\r"')
  echo "${v:-$2}"
}
pid_age() { # secondes depuis le lancement du processus $1 (champ 22 de /proc/pid/stat, en tops d'horloge)
  t=$(awk '{print $22}' "/proc/$1/stat" 2>/dev/null); [ -n "$t" ] || { echo 0; return; }
  echo $(( $(uptime_s) - t / 100 ))
}
wait_app() { # wait_app secondes_de_marche delai_max : OpenQiara en marche depuis au moins N s
  i=0
  while [ "$i" -lt "$2" ]; do
    p=$(app_pid) && [ "$(pid_age "$p")" -ge "$1" ] && return 0
    sleep 5; i=$((i + 5))
  done
  return 1
}
port80() { netstat -tln 2>/dev/null | grep -q ':80 '; }
qp_a_jour() { # les outils QIARA Plus installes sont ceux de ce paquet (empreintes integrees a qp-setup.sh)
  for t in qp-guard qp-update; do
    w=$(sed -n "s/^@@FILE $t //p" "$OQC/qp-setup.sh" | head -n 1)
    [ -n "$w" ] && [ "$(sha_of "$DATA/qp/$t")" = "$w" ] || return 1
  done
  w=$(sed -n "s/^@@FILE qp-launch //p" "$OQC/qp-setup.sh" | head -n 1); [ "$(sha_of "$APP")" = "$w" ]
}

# ---------------------------------------------------------------- reprise apres une coupure de courant
# Si le courant a coupe pendant le remplacement du binaire (etape 2), /data/openqiarad peut manquer : la camera ne serait
# plus une passerelle radio. Il est remis avant toute attente : V20 compacte (empreinte verifiee), sinon la copie de
# securite du binaire d'origine.
recover_app() {
  rm -f "$APP.oqc.tmp"
  [ -s "$APP" ] && return 0
  if [ -s "$V20C" ] && [ -s "$V20C.sha256" ]; then
    read -r w _x < "$V20C.sha256"
    if [ "$(sha_of "$V20C")" = "$w" ] && cp "$V20C" "$APP.oqc.tmp" && chmod 755 "$APP.oqc.tmp" && [ "$(sha_of "$APP.oqc.tmp")" = "$w" ] && sync && mv -f "$APP.oqc.tmp" "$APP" && sync; then
      log "REPRISE : $APP absent (coupure pendant le remplacement ?) : OpenQIARA Claude V20 compact remis"; return 0
    fi
  fi
  if [ -s "$OQC/sauvegarde/openqiarad-avant-v16" ] && cp -p "$OQC/sauvegarde/openqiarad-avant-v16" "$APP.oqc.tmp" && sync && mv -f "$APP.oqc.tmp" "$APP" && sync; then
    log "REPRISE : $APP absent : binaire d'origine remis depuis la copie de securite"; return 0
  fi
  rm -f "$APP.oqc.tmp"; log "ECHEC : $APP absent et aucune copie utilisable"; return 1
}

# ---------------------------------------------------------------- 2. binaire
swap_binary() { # remplace le binaire en service (camera sans QIARA Plus) par V20, avec copie de securite sur /media
  p=$(app_pid)
  cp -p "$APP" "$OQC/sauvegarde/openqiarad-avant-v16" 2>/dev/null && sync || { log "ECHEC : copie de securite du binaire en service impossible : rien change"; return 1; }
  log "copie de securite : $OQC/sauvegarde/openqiarad-avant-v16 ($(sha_of "$OQC/sauvegarde/openqiarad-avant-v16" | cut -c1-12))"
  # Arret puis remplacement : la boucle de boot.sh relance /data/openqiarad 10 s apres un arret. Le fichier est retire
  # avant la copie pour liberer sa place (le processus arrete ne le tient plus) : /data ne fait que 20 Mio.
  [ -n "$p" ] && kill "$p" 2>/dev/null
  i=0; while [ -n "$p" ] && [ -d "/proc/$p" ] && [ "$i" -lt 15 ]; do sleep 1; i=$((i + 1)); done
  [ -n "$p" ] && [ -d "/proc/$p" ] && kill -9 "$p" 2>/dev/null
  rm -f "$APP"; sync
  if cp "$V20C" "$APP.oqc.tmp" && chmod 755 "$APP.oqc.tmp" && [ "$(sha_of "$APP.oqc.tmp")" = "$WANTC" ] && sync && mv -f "$APP.oqc.tmp" "$APP" && sync; then
    sha_of "$OQC/sauvegarde/openqiarad-avant-v16" > "$ESSAI_SWAP"; sync
    log "OpenQIARA Claude V20 (version compacte) mis en place sous $APP ; boot.sh le relance"
    return 0
  fi
  rm -f "$APP.oqc.tmp"
  log "ECHEC : copie de V20 impossible (place sur $DATA : $(free_kb "$DATA") Kio) : binaire d'origine remis"
  cp -p "$OQC/sauvegarde/openqiarad-avant-v16" "$APP" && sync
  return 1
}

# restore_binary : remet le binaire d'origine (copie de securite de swap_binary) a la place d'une V20 qui ne tient pas en
# marche. Camera sans QIARA Plus : personne d'autre ne le ferait, et la passerelle radio de l'alarme resterait arretee.
# Copie ecrite a cote, relue, puis renommee ; la boucle de boot.sh relance le binaire remis dans les 10 s.
restore_binary() {
  b=$OQC/sauvegarde/openqiarad-avant-v16
  [ -s "$b" ] || { log "ECHEC : pas de copie de securite du binaire d'origine ($b)"; return 1; }
  p=$(app_pid); [ -n "$p" ] && kill -9 "$p" 2>/dev/null
  rm -f "$APP" "$APP.oqc.tmp"; sync
  if cp -p "$b" "$APP.oqc.tmp" && [ "$(sha_of "$APP.oqc.tmp")" = "$(sha_of "$b")" ] && sync && mv -f "$APP.oqc.tmp" "$APP"; then
    sync; rm -f "$ESSAI_SWAP"
    log "binaire d'origine remis sous $APP ($(sha_of "$APP" | cut -c1-12)) ; boot.sh le relance"; return 0
  fi
  rm -f "$APP.oqc.tmp"; log "ECHEC : binaire d'origine non remis (il le sera au prochain lancement de l'installeur)"; return 1
}
# echec_v20 message : V20 ne tient pas en marche. Si c'est l'installeur qui vient de la poser (temoin), le binaire
# d'origine est remis et l'installation est close (elle ne recommence pas a chaque demarrage).
echec_v20() {
  if [ -e "$ESSAI_SWAP" ] && ! is_launcher && restore_binary; then
    rm -f "$OQC/A-INSTALLER"; sync
    etat "echec : $1 ; le binaire d'origine a ete remis, la camera reste sur sa version d'origine"
  else etat "echec : $1"; fi
}
# recover_swap : le binaire a ete remplace par un passage precedent, interrompu avant de savoir si V20 tient (la camera
# a redemarre : chien de garde du microcontroleur apres 5 a 6 min sans OpenQiara, ou coupure de courant). On laisse a
# V20 90 s pour tourner 30 s de suite ; sinon le binaire d'origine est remis tout de suite, sans attendre davantage.
recover_swap() {
  [ -e "$ESSAI_SWAP" ] || return 0
  if is_launcher; then rm -f "$ESSAI_SWAP"; return 0; fi
  if wait_app 30 90; then log "REPRISE : OpenQIARA Claude V20 tient en marche apres le redemarrage"; rm -f "$ESSAI_SWAP"; return 0; fi
  log "REPRISE : OpenQIARA Claude V20, pose par l'installation, ne tient pas en marche apres un redemarrage"
  echec_v20 "OpenQIARA Claude V20 ne reste pas en marche"
  return 1
}

# menage_720p : vide /media/720p, ou l'ancien service hls-1080p rangeait les enregistrements des alarmes. Le service ne
# doit plus tourner (boot.sh l'arrete) ; le dossier doit etre un vrai dossier, pas un lien. L'accord ne vaut que pour ce
# passage : il est remis a non dans tous les cas, meme si rien n'a pu etre efface. Le resultat (fait, hls, incomplet,
# absent) est note dans menage.resultat pour le rapport ; « effaces » n'est ecrit qu'une fois le dossier constate vide.
menage_720p() {
  d=${OQC_720P:-/media/720p}; r=absent
  if [ ! -d "$d" ] || [ -L "$d" ]; then log "menage : $d absent, rien a effacer"
  elif pidof hls >/dev/null 2>&1; then r=hls; log "menage : service hls encore en marche, rien efface (a redemander a la prochaine mise a niveau)"
  else
    etat "menage-carte"
    av=$(free_kb "$(dirname "$d")"); find "$d" -mindepth 1 -maxdepth 1 -exec rm -rf {} \; 2>/dev/null; sync
    if [ -z "$(ls -A "$d" 2>/dev/null)" ]; then
      r=fait; log "menage : anciens enregistrements de l'application Qiara effaces a la demande ($av Kio libres avant, $(free_kb "$(dirname "$d")") apres)"
    else
      r=incomplet; log "menage : INCOMPLET, il reste des fichiers dans $d ($av Kio libres avant, $(free_kb "$(dirname "$d")") apres)"
    fi
  fi
  echo "$r" > "$OQC/menage.resultat"
  sed 's/^MENAGE_720P=.*/MENAGE_720P=non/' "$OQC/installation.conf" > "$OQC/installation.conf.tmp" && mv -f "$OQC/installation.conf.tmp" "$OQC/installation.conf"
}

# alarme_etat : « state » de l'alarme (disarmed, armed_away...), ou rien s'il est inconnu. Alarme integree : son fichier ;
# un etat arme y est cru. Fichier vide ou « disarmed », ou alarme geree par Home Assistant (mode alarmo) : la page de la
# camera est demandee aussi, et sa reponse l'emporte. Elle seule connait le mode en service : un mode change dans les
# reglages n'agit qu'au redemarrage (PRE-01). Limite : une page protegee par mot de passe ne repond pas a ce script ; un
# mode change et pas encore en service n'est alors pas vu.
etat_lu() { tr -d '\n' | sed -n 's/.*"state"[[:space:]]*:[[:space:]]*"\([a-z_]*\)".*/\1/p'; }
alarme_etat() {
  e=""
  if ! tr -d '\n' < "$DATA/openqiara.json" 2>/dev/null | grep -oE '"alarm"[[:space:]]*:[[:space:]]*\{[^}]*\}' | grep -qE '"mode"[[:space:]]*:[[:space:]]*"alarmo"'; then
    e=$(cat "$DATA/openqiara_alarm.json" 2>/dev/null | etat_lu)
  fi
  case "$e" in ''|disarmed) p=$(wget -q -T 5 -O - http://127.0.0.1/api/v1/alarm 2>/dev/null | etat_lu); e=${p:-$e};; esac
  echo "$e"
}
# attendre_desarmement : pas de redemarrage alarme armee (S-16), 24 h au plus. Etat inconnu : pas d'attente, comme avant ;
# mais une fois armee, seul un « disarmed » lu met fin a l'attente. --alarme-armee donne a l'outil : pas d'attente.
attendre_desarmement() {
  a=$(alarme_etat); case "$a" in ''|disarmed) return 0;; esac
  if [ "$(conf ALARME_ARMEE non)" = oui ]; then log "alarme non desarmee ($a) : redemarrage quand meme, comme demande (--alarme-armee)"; return 0; fi
  etat "attente-desarmement"; log "alarme non desarmee ($a) : la camera redemarrera des qu'elle sera desarmee, dans 24 h au plus"
  i=0
  while [ "$i" -lt "${OQC_ALARME_MAX:-86400}" ]; do
    sleep 60; i=$((i + 60))
    if [ "$(alarme_etat)" = disarmed ]; then log "alarme desarmee : redemarrage"; return 0; fi
  done
  log "alarme toujours armee apres $((i / 60)) min : redemarrage quand meme, pour finir l'installation"
}

do_install() {
  mkdir -p "$OQC/sauvegarde"
  log "== installation d'OpenQIARA Claude V20 et de QIARA Plus v10 : debut (uptime $(uptime_s) s)"
  etat "attente-demarrage"
  wait_app 60 "$WAIT_MAX" || { etat "echec : OpenQiara ne tourne pas depuis 60 s apres $WAIT_MAX s d'attente"; return 1; }
  for b in "$V20" "$V20C"; do
    [ -s "$b" ] && [ -s "$b.sha256" ] || { etat "echec : $b ou son empreinte absent"; return 1; }
    read -r w _x < "$b.sha256"; [ "$(sha_of "$b")" = "$w" ] || { etat "echec : empreinte de $b non conforme (copie abimee ?)"; return 1; }
  done
  read -r WANT _x < "$V20.sha256"; read -r WANTC _x < "$V20C.sha256"

  # 2. OpenQIARA Claude V20 en service
  etat "binaire"
  if [ -s "$OQC/openqiara-defauts.json" ] && [ ! -e "$DATA/openqiara-defauts.json.applique" ]; then
    cp "$OQC/openqiara-defauts.json" "$DATA/openqiara-defauts.json" && log "reglages par defaut deposes (fusionnes par OpenQiara a son demarrage, sans ecraser un reglage existant)"
  fi
  if is_launcher; then
    log "QIARA Plus deja installe : la version complete sera mise en essai a l'etape 3"
  else
    cur=$(sha_of "$APP")
    if [ "$cur" = "$WANTC" ] || [ "$cur" = "$WANT" ]; then
      log "V20 deja en service ($APP)"
      if [ -e "$DATA/openqiara-defauts.json" ]; then
        # deposes apres son demarrage : relance pour qu'il les fusionne
        p=$(app_pid); [ -n "$p" ] && kill "$p" 2>/dev/null && log "OpenQiara relance pour fusionner les reglages par defaut"
      fi
    else
      log "binaire en service : $(echo "$cur" | cut -c1-12) ($(wc -c < "$APP") octets) ; V20 compact : $(echo "$WANTC" | cut -c1-12)"
      swap_binary || { etat "echec : binaire non remplace (la camera reste sur sa version d'origine)"; return 1; }
    fi
  fi
  sleep 15
  # binaire remplace a l'instant (camera sans QIARA Plus) : 3 min au lieu de 5, pour que le binaire d'origine soit remis
  # et relance avant que le chien de garde du microcontroleur ne redemarre la camera (5 a 6 min sans OpenQiara)
  att=300; [ -e "$ESSAI_SWAP" ] && att=180
  wait_app 30 "$att" || { echec_v20 "OpenQIARA Claude V20 ne reste pas en marche"; return 1; }
  rm -f "$ESSAI_SWAP"
  v="(lanceur QIARA Plus)"; is_launcher || v=$("$APP" -version 2>/dev/null | head -n 1)
  log "OpenQiara en marche (pid $(app_pid)) ; version : ${v:-?}"
  grep -E "installation defaults (applied|not applied)" "$DATA/openqiarad.log" 2>/dev/null | tail -n 1 | cut -c1-240 >> "$LOG"

  # 3. QIARA Plus v10
  if [ "$(conf QIARA_PLUS oui)" = oui ] && ! { is_launcher && [ -f "$DATA/qp/qp-guard" ] && qp_a_jour; }; then
    etat "qiara-plus"
    mkdir -p "$DATA/qp"
    [ -f "$DATA/qp/guard.conf" ] || printf '%s\n' "# Reglages du surveillant QIARA Plus (lignes NOM=valeur ; voir la documentation)." \
      "ENABLE_WIFI_ACTIONS=1" "ENABLE_REBOOT=1" "SSH_SECOURS_PORT=$(conf SSH_SECOURS_PORT 0)" > "$DATA/qp/guard.conf"
    # guard.conf d'une version plus ancienne, sans SSH_SECOURS_PORT : le choix de l'installation y est ajoute
    grep -q '^SSH_SECOURS_PORT=' "$DATA/qp/guard.conf" || echo "SSH_SECOURS_PORT=$(conf SSH_SECOURS_PORT 0)" >> "$DATA/qp/guard.conf"
    is_launcher && [ -f "$DATA/qp/qp-guard" ] && log "QIARA Plus d'une version plus ancienne : outils mis a jour (emplacements et reglages conserves)"
    log "installation de QIARA Plus v10 (qp-setup.sh install --yes, jusqu'a 4 min)"
    if sh "$OQC/qp-setup.sh" install --yes >> "$LOG" 2>&1; then log "QIARA Plus v10 installe"
    else etat "echec : QIARA Plus non installe (retour arriere automatique fait par qp-setup ; OpenQIARA Claude V20 reste en service)"; return 1; fi
  fi
  # 3b. version complete dans l'emplacement new (sur /media), validee par le surveillant apres 3 min de bonne sante et de liaison MQTT
  if is_launcher && [ -f "$DATA/qp/qp-update" ]; then
    etat "version-complete"
    rs=$(cat "$DATA/qp/state/running_slot" 2>/dev/null)
    case "$rs" in factory) rb=$DATA/qp/slots/factory/openqiarad;; good|prev|new) rb=/media/qp/slots/$rs/openqiarad;; *) rb=;; esac
    if [ -n "$rb" ] && [ "$(sha_of "$rb")" = "$WANT" ]; then log "version complete deja en service (emplacement $rs)"
    else
      mkdir -p /media/qp && cp "$V20" /media/qp/incoming.oqc && sh "$DATA/qp/qp-update" stage /media/qp/incoming.oqc "$WANT" >> "$LOG" 2>&1 \
        || { rm -f /media/qp/incoming.oqc; etat "echec : mise en essai de la version complete impossible (la version compacte reste en service)"; return 1; }
      rm -f /media/qp/incoming.oqc
      : > "$DATA/qp/state/expected_stop"; p=$(app_pid); [ -n "$p" ] && kill "$p" 2>/dev/null
      log "version complete en essai (emplacement new) ; attente de sa validation par le surveillant (10 min au plus)"
      i=0; while [ "$i" -lt "${OQC_PROMOTE_MAX:-600}" ] && [ -e "$DATA/qp/state/trial" ]; do sleep 10; i=$((i + 10)); done
      if [ -e "$DATA/qp/state/trial" ]; then log "ATTENTION : essai pas encore valide apres $i s (liaison MQTT ?) : il se poursuit, le surveillant le validera ou l'annulera"
      else log "version complete validee : $(cat /tmp/qp/last_update_result 2>/dev/null)"; fi
    fi
  fi

  # 4. services du cloud
  if [ "$(conf SERVICES_CLOUD neutraliser)" = neutraliser ]; then
    etat "services-cloud"
    if [ -d "$OQC/sauvegarde/services-cloud" ]; then log "services du cloud deja neutralises (copie de securite presente)"
    else sh "$OQC/services-cloud.sh" neutraliser >> "$LOG" 2>&1 || log "ATTENTION : neutralisation des services du cloud incomplete (sans gravite : boot.sh les arrete de toute facon)"; fi
  fi

  # 4b. anciens enregistrements de l'application Qiara, seulement si l'utilisateur l'a demande
  [ "$(conf MENAGE_720P non)" = oui ] && menage_720p

  # 4c. binaires deposes par les installations des autres versions : 19 Mio par version, deja copies dans les emplacements
  # de QIARA Plus. Tout sauf ceux de ce paquet, sans liste de versions a tenir a jour (S-20)
  for f in "$OQC"/openqiarad-claude-v[0-9][0-9] "$OQC"/openqiarad-claude-v[0-9][0-9]-compact "$OQC"/openqiarad-claude-v[0-9][0-9]*.sha256; do
    case "$f" in "$V20"|"$V20.sha256"|"$V20C"|"$V20C.sha256") continue;; esac
    [ -f "$f" ] && rm -f "$f"
  done

  # 5. redemarrage, alarme desarmee. L'installation est notee faite avant l'attente : une coupure de courant pendant
  # celle-ci vaut redemarrage, il ne reste alors que la verification
  rm -f "$OQC/A-INSTALLER" "$ESSAIS"; : > "$OQC/A-VERIFIER"; sync
  attendre_desarmement
  etat "redemarrage"
  log "installation terminee : redemarrage pour appliquer les reglages video (codec, debit, image cle)"
  if [ -d /tmp/qp/cmd ] && is_launcher; then : > /tmp/qp/cmd/reboot-installation; sleep 60; fi   # par le surveillant (journal, instantane)
  $REBOOT_CMD
}

# installer_compter : joue l'installation et compte ses echecs. Un echec laisse A-INSTALLER, donc l'etape est rejouee au
# demarrage suivant ; au 3e echec elle ne l'est plus, et l'etat dit comment reprendre (S-03), sauf si la camera n'a plus
# son programme. Une coupure de courant en cours d'installation n'est pas comptee : l'installation reprend au demarrage
# suivant, comme avant.
installer_compter() {
  do_install && return 0
  [ -e "$OQC/A-INSTALLER" ] || return 0   # deja close (binaire d'origine remis), ou redemarrage ordonne
  n=$(cat "$ESSAIS" 2>/dev/null); case "$n" in ''|*[!0-9]*) n=0;; esac; n=$((n + 1))
  echo "$n" > "$ESSAIS"; e=$(cat "$ETAT" 2>/dev/null); e=${e#echec : }
  if [ ! -s "$APP" ] || [ -e "$ESSAI_SWAP" ]; then
    # plus de programme, ou binaire d'origine pas encore remis : seul l'installeur le fait (recover_app, recover_swap), il
    # doit donc revenir a chaque demarrage, quel que soit le nombre d'essais (R5-03)
    sync; etat "echec : $e ; le programme de la camera n'a pas encore pu etre remis (carte SD usee ou pleine ?) : nouvel essai a chaque prochain demarrage de la camera"
  elif [ "$n" -ge 3 ]; then
    rm -f "$OQC/A-INSTALLER" "$ESSAIS"; sync
    etat "echec : installation arretee apres $n essais ; elle ne sera plus rejouee au demarrage. Pour reprendre, relancer l'outil de mise a niveau. Raison : $e"
  else sync; etat "echec : $e (essai $n sur 3 : nouvel essai au prochain demarrage de la camera, ou relancer l'outil de mise a niveau)"; fi
}

# ---------------------------------------------------------------- 6. verification
do_verify() {
  log "== verification apres redemarrage (uptime $(uptime_s) s)"
  wait_app 60 "$WAIT_MAX" || log "ATTENTION : OpenQiara pas en marche depuis 60 s"
  sleep 30
  R=$OQC/rapport.txt; ok=1
  {
    echo "Rapport d'installation OpenQIARA Claude V20 / QIARA Plus v10 - $(date '+%Y-%m-%d %H:%M:%S')"
    echo
    p=$(app_pid); [ -n "$p" ] && echo "OK   OpenQiara en marche (pid $p, depuis $(pid_age "$p") s)" || { echo "KO   OpenQiara absent"; ok=0; }
    port80 && echo "OK   interface web : port 80 ouvert" || { echo "KO   port 80 ferme"; ok=0; }
    if is_launcher && [ -f "$DATA/qp/qp-guard" ]; then
      echo "OK   QIARA Plus installe : emplacement en service $(cat "$DATA/qp/state/running_slot" 2>/dev/null)"
      gp=$(cat /tmp/qp/guard.lock/pid 2>/dev/null); [ -n "$gp" ] && [ -d "/proc/$gp" ] && echo "OK   surveillant en marche (pid $gp)" || { echo "KO   surveillant absent"; ok=0; }
    elif [ "$(conf QIARA_PLUS oui)" = oui ]; then echo "KO   QIARA Plus non installe"; ok=0
    else echo "--   QIARA Plus non demande"; fi
    # la version en service est-elle celle de ce paquet ? (un essai annule par QIARA Plus laisse la version precedente
    # en service, et rien d'autre dans ce rapport ne le montrait)
    if is_launcher && [ -f "$DATA/qp/qp-guard" ]; then
      rs=$(cat "$DATA/qp/state/running_slot" 2>/dev/null)
      case "$rs" in factory) rb=$DATA/qp/slots/factory/openqiarad;; good|prev|new) rb=/media/qp/slots/$rs/openqiarad;; *) rb=;; esac
    else rb=$APP; fi
    cur=; [ -n "$rb" ] && cur=$(sha_of "$rb")
    w1=; w2=; [ -s "$V20.sha256" ] && read -r w1 _x < "$V20.sha256"; [ -s "$V20C.sha256" ] && read -r w2 _x < "$V20C.sha256"
    if [ -z "$w1$w2" ]; then echo "--   version en service non controlee (empreintes du paquet absentes de $OQC)"
    elif [ -n "$cur" ] && { [ "$cur" = "$w1" ] || [ "$cur" = "$w2" ]; }; then echo "OK   version en service : OpenQIARA Claude V20"
    else
      echo "KO   la version en service n'est pas OpenQIARA Claude V20 (empreinte $(echo "${cur:-inconnue}" | cut -c1-12)) : essai annule par QIARA Plus ? $(cat /tmp/qp/last_update_result "$DATA/qp/state/last_update_result" 2>/dev/null | head -n 1 | cut -c1-120)"; ok=0
    fi
    hl=; for q in /proc/[0-9]*; do [ "$(cat "$q/comm" 2>/dev/null)" = hlcamd ] && hl=$(tr '\0' ' ' < "$q/cmdline"); done
    [ -n "$hl" ] && echo "OK   hlcamd : $(echo "$hl" | grep -oE -- '--(use-h26[45]|1080p-bitrate [0-9]+|gop-denum [0-9]+|iv-detection [01])' | tr '\n' ' ')" || { echo "KO   hlcamd absent"; ok=0; }
    # liaison MQTT : etat publie par OpenQiara pour le surveillant (mqtt=1 connecte), sinon le journal
    m=$(sed -n 's/^mqtt=//p' /tmp/qp/health 2>/dev/null | head -n 1)
    if [ "$m" = 1 ]; then echo "OK   liaison MQTT etablie (Home Assistant)"
    elif [ "$m" = 0 ]; then echo "KO   liaison MQTT coupee : adresse, compte ou mot de passe du courtier ? ($(grep -iE 'mqtt' "$DATA/openqiarad.log" 2>/dev/null | grep -iE 'error|fail|refused|not authori' | tail -n 1 | cut -c1-160))"; ok=0
    elif grep -q 'mqtt connected' "$DATA/openqiarad.log" 2>/dev/null; then echo "OK   liaison MQTT etablie (journal)"
    else echo "KO   aucune liaison MQTT vue dans le journal (courtier joignable ? adresse, compte ?)"; ok=0; fi
    [ -e "$DATA/qp/state/trial" ] && { echo "KO   version complete encore en essai, non validee par le surveillant (liaison MQTT ?)"; ok=0; }
    echo "--   configuration video : $(tr -d '\n' < "$DATA/openqiara.json" 2>/dev/null | grep -oE '"video"[[:space:]]*:[[:space:]]*\{[^}]*\}' | tr -s ' ')"
    [ -e "$DATA/openqiara-defauts.json.applique" ] && echo "OK   reglages par defaut appliques" || { [ -e "$DATA/openqiara-defauts.json" ] && { echo "KO   reglages par defaut pas encore appliques"; ok=0; }; }
    [ -d "$OQC/sauvegarde/services-cloud" ] && echo "OK   services du cloud neutralises (retour : sh $OQC/services-cloud.sh retour)" || echo "--   services du cloud non neutralises"
    case "$(cat "$OQC/menage.resultat" 2>/dev/null)" in
      fait)      echo "OK   anciens enregistrements de l'application Qiara effaces (/media/720p), comme demande";;
      hls)       echo "--   ATTENTION : anciens enregistrements NON effaces (le service hls tournait encore) ; a redemander a la prochaine mise a niveau";;
      incomplet) echo "--   ATTENTION : anciens enregistrements effaces en partie seulement (voir $LOG)";;
    esac
    echo "--   place libre : /data $(free_kb "$DATA") Kio, /media $(free_kb /media) Kio"
    echo
    [ "$ok" = 1 ] && echo "RESULTAT : installation reussie" || echo "RESULTAT : a verifier (voir $LOG)"
  } > "$R.tmp" 2>&1
  mv -f "$R.tmp" "$R"; cat "$R" >> "$LOG"
  rm -f "$OQC/A-VERIFIER" "$OQC/menage.resultat"; sync
  [ "$ok" = 1 ] && etat "termine" || etat "termine avec reserves (voir $R)"
}

case "${1:-auto}" in
  etat)     cat "$ETAT" 2>/dev/null || echo "(pas d'installation)"; [ -f "$OQC/rapport.txt" ] && { echo; cat "$OQC/rapport.txt"; }
            [ -d "$LOCK" ] && echo "(installer.sh en cours ; journal : $LOG)"; exit 0 ;;
  auto|verifier) ;;
  *)        echo "usage : sh installer.sh [auto|verifier|etat]"; exit 2 ;;
esac
# verrou : un seul installer.sh a la fois ; un verrou laisse par un installeur tue (pid disparu, ou repris
# par un autre programme) est repris
if ! mkdir "$LOCK" 2>/dev/null; then
  lp=$(cat "$LOCK/pid" 2>/dev/null)
  if [ -n "$lp" ] && tr '\0' ' ' < "/proc/$lp/cmdline" 2>/dev/null | grep -q installer.sh; then echo "installer.sh tourne deja (pid $lp)"; exit 0; fi
  rm -rf "$LOCK"; mkdir "$LOCK" 2>/dev/null || { echo "verrou $LOCK impossible"; exit 1; }
fi
echo $$ > "$LOCK/pid"
trap 'rm -rf "$LOCK"' EXIT
recover_app
case "$1" in
  verifier) do_verify ;;
  *)        if [ -e "$OQC/A-INSTALLER" ]; then recover_swap && installer_compter; elif [ -e "$OQC/A-VERIFIER" ]; then do_verify; fi ;;
esac
