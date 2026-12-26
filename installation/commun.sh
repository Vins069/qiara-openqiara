# commun.sh : fonctions partagees par preparer-carte-sd.sh et mettre-a-niveau.sh (bash, Linux, macOS ou WSL).
# Lecture du fichier de configuration (lu, jamais execute) et fabrication des fichiers poses sur la camera.

msg()  { printf '%s\n' "$*"; }
ok()   { printf '  ok    %s\n' "$*"; }
info() { printf '  info  %s\n' "$*"; }
err()  { ERR_DITE=1; printf 'ERREUR : %s\n' "$*" >&2; exit 1; }   # ERR_DITE : la raison de l'arret est deja affichee
# signaux_attraper : Ctrl-C, fenetre fermee ou arret demande font sortir avec le code habituel (128 + signal). Sans cela, bash
# joue la fonction de fin avec le code de la derniere commande reussie (0) : elle croit que tout s'est bien passe (R5-02, R5-06).
# signaux_ignorer : a partir de la, ils n'interrompent plus rien, ni l'outil ni les commandes qu'il lance.
# INTERROMPU=1 : l'arret vient d'un de ces signaux, et non d'une commande en echec.
INTERROMPU=0
signaux_attraper() {
  trap 'INTERROMPU=1; exit 129' HUP; trap 'INTERROMPU=1; exit 130' INT; trap 'INTERROMPU=1; exit 131' QUIT
  trap 'INTERROMPU=1; exit 141' PIPE; trap 'INTERROMPU=1; exit 143' TERM
}
signaux_ignorer() { trap '' HUP INT QUIT PIPE TERM; }

# option_valeur <option> <nombre d'arguments restants> <argument suivant> : une option sans sa valeur est refusee, avec un message.
option_valeur() {
  if [ "$2" -lt 2 ]; then err "l'option $1 attend une valeur juste apres elle (voir --aide)"; fi
  case "$3" in --*) err "l'option $1 attend une valeur juste apres elle, pas une autre option (lu : $3 ; voir --aide)";; esac
}
# demander <question> : pose la question ; la reponse va dans REPONSE. Entree fermee (pas de terminal) : arret, avec la raison.
demander() {
  REPONSE=""
  printf '%s' "$1"
  if ! read -r REPONSE && [ -z "$REPONSE" ]; then
    msg ""; err "aucune reponse possible (entree fermee) : arret, rien n'a ete ecrit. Lancer l'outil dans une fenetre de terminal, ou ajouter --oui pour accepter sans question"
  fi
}

# cfg_charger fichier : lit les lignes NOM=valeur dans des variables CFG_NOM (guillemets et fins de ligne Windows retires).
cfg_charger() {
  [ -f "$1" ] || err "fichier de configuration introuvable : $1"
  local ligne nom val
  while IFS= read -r ligne || [ -n "$ligne" ]; do
    ligne=${ligne%$'\r'}
    ligne=${ligne#$'\xEF\xBB\xBF'}   # marque d'ordre des octets d'un fichier enregistre par le Bloc-notes
    case "$ligne" in ''|'#'*) continue;; esac
    case "$ligne" in *=*) ;; *) continue;; esac
    nom=${ligne%%=*}; val=${ligne#*=}
    nom=$(printf '%s' "$nom" | tr -d ' \t')
    case "$nom" in *[!A-Z0-9_]*|'') continue;; esac
    case "$val" in \"*\") val=${val#\"}; val=${val%\"};; esac
    printf -v "CFG_$nom" '%s' "$val"
  done < "$1"
}
cfg() { local v="CFG_$1"; printf '%s' "${!v:-$2}"; }

# entier_normal nom valeur : chiffres seulement, puis forme decimale sans zeros de tete (« 0022 » devient 22 ;
# un zero de tete donnerait un JSON invalide ou un nombre lu en octal par le shell de la camera).
entier_normal() { case "$2" in ''|*[!0-9]*) err "$1 doit etre un nombre entier (lu : $2)";; esac; printf '%s' "$((10#$2))"; }

# dossier_utilisateur : dossier personnel de l'utilisateur qui a lance l'outil, meme sous sudo (qui remet HOME a /root
# sous Ubuntu, Debian et Fedora : « ~ » designerait alors les cles de root, pas celles de l'utilisateur).
dossier_utilisateur() {
  local d=""
  if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
    if command -v getent >/dev/null 2>&1; then d=$(getent passwd "$SUDO_USER" | cut -d: -f6); fi
    [ -n "$d" ] || d=$(eval "printf '%s' ~$(printf '%q' "$SUDO_USER")" 2>/dev/null) || d=""
    case "$d" in /*) ;; *) d="";; esac
  fi
  printf '%s' "${d:-$HOME}"
}

# cfg_verifier_wifi : nom et mot de passe du Wi-Fi (preparation de la carte, ou correction du Wi-Fi seul).
cfg_verifier_wifi() {
  WIFI_SSID=$(cfg WIFI_SSID ""); WIFI_PASS=$(cfg WIFI_MOT_DE_PASSE "")
  [ -n "$WIFI_SSID" ] || err "WIFI_SSID est vide"
  [ "$(printf '%s' "$WIFI_SSID" | wc -c)" -le 32 ] || err "WIFI_SSID : un nom de Wi-Fi fait 32 octets au plus (une lettre accentuee en compte deux)"
  [ -n "$WIFI_PASS" ] || err "WIFI_MOT_DE_PASSE est vide"
  [ ${#WIFI_PASS} -ge 8 ] && [ ${#WIFI_PASS} -le 64 ] || err "WIFI_MOT_DE_PASSE : un mot de passe WPA2 fait de 8 a 64 caracteres (lu : ${#WIFI_PASS})"
}

# cfg_verifier mode : controle les valeurs (mode = carte ou ssh) et pose les variables normalisees.
cfg_verifier() {
  CODEC=$(cfg CODEC h265); DETECTION=$(cfg DETECTION_INTERNE oui); REGLAGES=$(cfg REGLAGES_IMAGE deverrouilles)
  QIARA_PLUS=$(cfg QIARA_PLUS oui); SERVICES_CLOUD=$(cfg SERVICES_CLOUD neutraliser); HOMEKIT=$(cfg HOMEKIT non)
  DEBIT=$(entier_normal DEBIT "$(cfg DEBIT 2500000)") || exit 1
  IMAGE_CLE=$(entier_normal IMAGE_CLE "$(cfg IMAGE_CLE 1)") || exit 1
  SSH_SECOURS=$(entier_normal SSH_SECOURS_PORT "$(cfg SSH_SECOURS_PORT 0)") || exit 1
  case "$CODEC" in h264|h265) ;; *) err "CODEC doit valoir h264 ou h265 (lu : $CODEC)";; esac
  [ "$DEBIT" -ge 500000 ] && [ "$DEBIT" -le 8000000 ] || err "DEBIT : de 500000 a 8000000 (lu : $DEBIT)"
  # IMAGE_CLE = option --gop-denum de hlcamd : groupe de 30/N images, une image cle toutes les 1/N s (1 -> 1 s, 2 -> 0,5 s, mesure)
  [ "$IMAGE_CLE" -ge 1 ] && [ "$IMAGE_CLE" -le 2 ] || err "IMAGE_CLE : 1 (une image cle par seconde) ou 2 (toutes les 0,5 s) (lu : $IMAGE_CLE)"
  case "$DETECTION" in oui|non) ;; *) err "DETECTION_INTERNE : oui ou non";; esac
  case "$REGLAGES" in deverrouilles|verrouilles) ;; *) err "REGLAGES_IMAGE : deverrouilles ou verrouilles";; esac
  case "$QIARA_PLUS" in oui|non) ;; *) err "QIARA_PLUS : oui ou non";; esac
  case "$SERVICES_CLOUD" in neutraliser|laisser) ;; *) err "SERVICES_CLOUD : neutraliser ou laisser";; esac
  # ports deja pris sur la camera : 22 (SSH), 53 (dnsmasq), 80 (interface web), 5353 (mDNS), 8554 (RTSP)
  [ "$SSH_SECOURS" -le 65535 ] || err "SSH_SECOURS_PORT : 0, ou un port de 1024 a 65535 (lu : $SSH_SECOURS)"
  case "$SSH_SECOURS" in 0) ;; 22|53|80|5353|8554) err "SSH_SECOURS_PORT : le port $SSH_SECOURS est deja utilise sur la camera (prendre par exemple 2222)";;
    *) [ "$SSH_SECOURS" -ge 1024 ] || err "SSH_SECOURS_PORT : 0, ou un port de 1024 a 65535 (lu : $SSH_SECOURS)";; esac
  case "$HOMEKIT" in oui|non) ;; *) err "HOMEKIT : oui ou non";; esac
  [ "$HOMEKIT" = oui ] && [ "$CODEC" = h265 ] && err "HOMEKIT=oui exige CODEC=h264 (Apple Maison ne lit pas le H.265)"
  CLE=$(cfg CLE_SSH_PUBLIQUE "")
  case "$CLE" in "~"|"~/"*) CLE="$(dossier_utilisateur)${CLE#\~}";; esac
  if [ "$1" = carte ]; then
    cfg_verifier_wifi
    [ -n "$CLE" ] || err "CLE_SSH_PUBLIQUE est vide : sans cle, personne ne pourra se connecter a la camera"
    MQTT_SERVEUR=$(cfg MQTT_SERVEUR ""); MQTT_PORT=$(entier_normal MQTT_PORT "$(cfg MQTT_PORT 1883)") || exit 1
    [ -n "$MQTT_SERVEUR" ] || err "MQTT_SERVEUR est vide"
    # adresse seule (192.168.1.10, homeassistant.local), ou precedee d'un schema : ssl://, tls://, mqtts:// pour une
    # liaison chiffree (OpenQiara les accepte), tcp:// ou mqtt:// sans chiffrement. Le port va dans MQTT_PORT.
    MQTT_SCHEMA=tcp
    case "$MQTT_SERVEUR" in
      *://*) MQTT_SCHEMA=${MQTT_SERVEUR%%://*}; MQTT_SERVEUR=${MQTT_SERVEUR#*://}
             case "$MQTT_SCHEMA" in tcp|mqtt|ssl|tls|mqtts) ;; *) err "MQTT_SERVEUR : schema « $MQTT_SCHEMA:// » inconnu (tcp, mqtt, ssl, tls ou mqtts)";; esac;;
    esac
    case "$MQTT_SERVEUR" in
      ''|*[[:space:]/]*|*:*) err "MQTT_SERVEUR : l'adresse seule, sans espace, sans « / » et sans « :port » (le port va dans MQTT_PORT ; exemple : 192.168.1.10)";;
    esac
    [ "$MQTT_PORT" -ge 1 ] && [ "$MQTT_PORT" -le 65535 ] || err "MQTT_PORT : de 1 a 65535 (lu : $MQTT_PORT)"
  fi
  if [ -n "$CLE" ]; then
    [ -f "$CLE" ] || err "cle publique introuvable : $CLE (creer une cle : ssh-keygen -t ed25519)"
    case "$(head -c 40 "$CLE")" in ssh-ed25519\ *|ssh-rsa\ *|ecdsa-sha2-*) ;; *) err "$CLE n'est pas une cle publique SSH (prendre le fichier .pub)";; esac
  fi
}

# json_chaine valeur : chaine JSON echappee (guillemets compris).
json_chaine() {
  local s=$1 o='' c i
  for ((i = 0; i < ${#s}; i++)); do
    c=${s:i:1}
    case "$c" in
      '"') o+='\"';; '\') o+='\\';;
      $'\n') o+='\n';; $'\r') o+='\r';; $'\t') o+='\t';;
      *) if [[ "$c" < ' ' ]]; then o+=$(printf '\\u%04x' "'$c"); else o+=$c; fi;;
    esac
  done
  printf '"%s"' "$o"
}

# fichier_defauts sortie : reglages par defaut, fusionnes par OpenQiara a son demarrage la ou sa configuration ne dit rien.
fichier_defauts() {
  local iv=true lock=false
  [ "$DETECTION" = non ] && iv=false
  [ "$REGLAGES" = verrouilles ] && lock=true
  # pas de « rtsp_enabled » ici : un choix deja fait sur la camera (RTSP coupe) doit rester tel quel
  printf '{"video":{"codec":"%s","bitrate":%s,"gop_denum":%s,"iv_detection":%s,"lock":%s}}\n' \
    "$CODEC" "$DEBIT" "$IMAGE_CLE" "$iv" "$lock" > "$1"
}

# fichier_openqiara sortie : configuration initiale d'OpenQiara (carte SD neuve seulement).
fichier_openqiara() {
  local hk=false user pass pref
  [ "$HOMEKIT" = oui ] && hk=true
  user=$(json_chaine "$(cfg MQTT_UTILISATEUR "")"); pass=$(json_chaine "$(cfg MQTT_MOT_DE_PASSE "")")
  pref=$(json_chaine "$(cfg MQTT_PREFIXE openqiara)")
  cat > "$1" <<EOF
{
  "mqtt": {
    "broker": $(json_chaine "$MQTT_SCHEMA://$MQTT_SERVEUR:$MQTT_PORT"),
    "username": $user,
    "password": $pass,
    "topic_prefix": $pref
  },
  "homekit": {
    "enabled": $hk
  },
  "rtsp": {
    "enabled": true
  },
  "admin": {}
}
EOF
}

# fichier_installation sortie : choix lus par installer.sh sur la camera.
fichier_installation() {
  printf '%s\n' "# Choix de l'installation (fabrique par l'outil d'installation, lu par installer.sh)" \
    "QIARA_PLUS=$QIARA_PLUS" "SERVICES_CLOUD=$SERVICES_CLOUD" "SSH_SECOURS_PORT=$SSH_SECOURS" \
    "MENAGE_720P=${MENAGE_720P:-non}" "ALARME_ARMEE=$(if [ "${ALARME_ARMEE:-0}" = 1 ]; then echo oui; else echo non; fi)" > "$1"
}

# menage_demander occupation [maintenant] : propose d'effacer les anciens enregistrements de l'application Qiara
# (/media/720p), que plus rien n'efface depuis l'arret de ce service. Pose MENAGE_720P ; l'effacement est fait par la
# camera (installer.sh), ou tout de suite par l'outil quand la place manque pour deposer le paquet (« maintenant »).
# Jamais sans un « o » explicite : ni avec --oui, ni en essai a blanc.
menage_demander() {
  local r=""
  MENAGE_720P=non
  info "anciens enregistrements de l'application Qiara sur la carte (/media/720p) : $1"
  if [ "$OUI" = 1 ] || [ "$ESSAI" = 1 ]; then info "ils sont gardes (relancer sans --oui pour pouvoir les effacer)"; return 0; fi
  printf 'Les effacer DEFINITIVEMENT pour liberer la carte ? [o/N] '; read -r r || r=""
  case "$r" in
    [oOyY]*) MENAGE_720P=oui
      if [ "${2:-}" = maintenant ]; then ok "accord note : ils sont effaces tout de suite, avant le depot du paquet"
      else ok "ils seront effaces par la camera pendant l'installation"; fi;;
    *) info "ils sont gardes";;
  esac
}

# BLOC_POST_BOOT : bloc ajoute a /data/post_boot.sh, qui lance installer.sh tant qu'une etape reste a faire.
BLOC_DEBUT='# >>> openqiara-claude (ne pas modifier ce bloc) >>>'
BLOC_FIN='# <<< openqiara-claude <<<'
bloc_post_boot() {
  printf '%s\n%s\n%s\n' "$BLOC_DEBUT" \
    '[ -f /media/oqc/installer.sh ] && { [ -e /media/oqc/A-INSTALLER ] || [ -e /media/oqc/A-VERIFIER ]; } && ( nohup sh /media/oqc/installer.sh auto >/dev/null 2>&1 & )' \
    "$BLOC_FIN"
}

# BOOT_PUBLIES : les scripts de demarrage (boot.sh) publies par OpenQIARA Claude, par empreinte. Tout autre script est
# personnel : modifie par l'utilisateur, ou pose par un autre outil. Seul endroit ou les outils ont cette liste ; un essai
# la compare a celle du programme (bootsh.Published) et au script de ce paquet (cas/s-05-boot-personnel.sh).
BOOT_PUBLIES="19a30e100809bcc8a07873093e9961d644c23a6517802e339e0d7caf04e02e10:V15
c401f128159167844861915d08c9f4bc079333f1f9e3ae1482babeb523ca91e6:V16_ou_V17
fc8638117c0fb1972335af4182bbbd41a8ec4697f903720f5b8d90de931e582a:V18
eb80d3057c2f782267763a8b53dc4c9dde9e6b41847e653030dc6a92679e1697:V19"
# boot_version empreinte : version du script publie qui a cette empreinte ; echec si aucune (script personnel).
boot_version() {
  local l
  for l in $BOOT_PUBLIES; do if [ -n "$1" ] && [ "${l%%:*}" = "$1" ]; then printf '%s' "${l#*:}" | tr _ ' '; return 0; fi; done
  return 1
}

# script_etape4 : le script joue SUR la camera a l'etape 4 de la mise a niveau par SSH (boot.sh et post_boot.sh), par
# le shell de la camera (BusyBox ash). Regles (audit E2-05, essais/scripts-camera/cas/e2-05-etape-4.sh) :
#   - chaque etape est controlee par un « if » : sous « set -e », un cp en echec au milieu d'une liste && n'arrete PAS
#     le script, qui annoncait alors « boot.sh remplace » sur une carte pleine ;
#   - toute copie est ecrite a cote, relue (cmp), puis renommee : une copie vide ou tronquee ne passe jamais pour une
#     sauvegarde, et boot.sh est a tout instant l'ancien ou le nouveau, entier ;
#   - le script en service est garde a chaque remplacement (/data/boot.sh.precedent) ;
#   - le nouveau boot.sh est lu sans erreur par /bin/bash (son shell) avant de prendre la place de l'ancien.
# script_etape4 <choix> <empreinte>, pour /data/boot.sh (S-05) :
#   connu      script publie par OpenQIARA Claude : il est remplace ;
#   personnel  script personnel dont l'utilisateur a accepte le remplacement : une copie de plus, a son nom
#              (/data/boot.sh.personnel-<empreinte>), qu'aucun passage suivant n'ecrase ;
#   garder     (et tout autre mot, ou rien) boot.sh n'est pas touche.
# <empreinte> (sha256) : celle du script sur lequel le choix a ete fait, au debut. Si /data/boot.sh n'est plus celui-la,
# il n'est pas remplace : personne n'a donne son accord pour ce nouveau script (R5-04).
# Codes de sortie : 4 = boot.sh non remplace, 3 = post_boot.sh non modifie ; dans les deux cas l'ancien reste en service.
script_etape4() { case "${1:-}" in connu|personnel) echo "BOOT=$1";; *) echo "BOOT=garder";; esac; echo "ATTENDU=${2:-}"; cat <<'ETAPE4'
set -e
garder() { # garder <fichier> <copie>
  rm -f "$2.tmp"
  if cp -p "$1" "$2.tmp" && cmp -s "$1" "$2.tmp" && mv -f "$2.tmp" "$2"; then return 0; fi
  rm -f "$2.tmp"; return 1
}
rm -f /data/boot.sh.oqc.tmp /data/post_boot.sh.oqc.tmp /data/boot.sh.avant-v16.tmp /data/boot.sh.precedent.tmp /data/post_boot.sh.avant-v16.tmp
if [ "$BOOT" = garder ]; then echo "votre script de demarrage est garde tel quel (/data/boot.sh)"
elif ! cmp -s /media/oqc/boot.sh /data/boot.sh; then
  if [ "$(sha256sum /data/boot.sh | cut -d" " -f1)" != "$ATTENDU" ]; then
    echo "ECHEC /data/boot.sh a change depuis le debut de l operation : il n est pas remplace. Relancer l outil, il le regardera de nouveau"; exit 4
  fi
  if [ "$BOOT" = personnel ]; then
    p=$(sha256sum /data/boot.sh | cut -c1-12); p=/data/boot.sh.personnel-$p; rm -f "$p.tmp"
    if ! cmp -s /data/boot.sh "$p" && ! garder /data/boot.sh "$p"; then
      echo "ECHEC copie de votre script de demarrage impossible (place sur /data ?) : rien n a ete change"; exit 4
    fi
    echo "votre script de demarrage est garde sur la camera : $p"
  fi
  if [ ! -s /data/boot.sh.avant-v16 ] && ! garder /data/boot.sh /data/boot.sh.avant-v16; then
    echo "ECHEC copie de securite de boot.sh impossible (place sur /data ?) : rien n a ete change"; exit 4
  fi
  if ! garder /data/boot.sh /data/boot.sh.precedent; then
    echo "ECHEC copie du boot.sh en service impossible (place sur /data ?) : rien n a ete change"; exit 4
  fi
  if cp /media/oqc/boot.sh /data/boot.sh.oqc.tmp && chmod 755 /data/boot.sh.oqc.tmp && cmp -s /media/oqc/boot.sh /data/boot.sh.oqc.tmp \
     && /bin/bash -n /data/boot.sh.oqc.tmp 2>/dev/null && sync && mv -f /data/boot.sh.oqc.tmp /data/boot.sh; then
    sync; echo "boot.sh remplace (le script precedent est garde : /data/boot.sh.precedent)"
  else
    rm -f /data/boot.sh.oqc.tmp
    echo "ECHEC boot.sh non remplace (place sur /data, ou script refuse par le shell de la camera) : l ancien reste en service"; exit 4
  fi
fi
if [ ! -f /data/post_boot.sh ]; then
  if ! echo "# /data/post_boot.sh : reglages locaux, execute par boot.sh a la fin du demarrage." > /data/post_boot.sh; then
    echo "ECHEC post_boot.sh impossible a creer (place sur /data ?)"; exit 3
  fi
fi
# un bloc d une version precedente (« openqiara-claude-v15 ») fait la meme chose : il est garde tel quel
if ! grep -q ">>> openqiara-claude" /data/post_boot.sh; then
  if ! garder /data/post_boot.sh /data/post_boot.sh.avant-v16; then
    echo "ECHEC copie de securite de post_boot.sh impossible (place sur /data ?) : il n a pas ete modifie"; exit 3
  fi
  # bloc place en tete (apres une eventuelle ligne #!) : un « exit » plus bas dans le fichier ne l empeche pas de s executer
  if { if head -n 1 /data/post_boot.sh | grep -q "^#!"; then head -n 1 /data/post_boot.sh; cat /media/oqc/post_boot-bloc.txt; echo; tail -n +2 /data/post_boot.sh
       else cat /media/oqc/post_boot-bloc.txt; echo; cat /data/post_boot.sh; fi; } > /data/post_boot.sh.oqc.tmp 2>/dev/null; then ecrit=1; else ecrit=0; fi
  # entier (carte pleine : fichier tronque, que « sh -n » peut accepter) : la taille attendue est celle du bloc, plus une ligne vide, plus l ancien fichier
  a=$(wc -c < /data/post_boot.sh); b=$(wc -c < /media/oqc/post_boot-bloc.txt); n=$(wc -c < /data/post_boot.sh.oqc.tmp)
  if [ "$ecrit" != 1 ] || [ $((n)) -ne $((a + b + 1)) ] || ! sh -n /data/post_boot.sh.oqc.tmp 2>/dev/null; then
    rm -f /data/post_boot.sh.oqc.tmp; echo "ECHEC post_boot.sh modifie incomplet ou invalide (place sur /data ?) : il n a pas ete modifie"; exit 3
  fi
  if mv -f /data/post_boot.sh.oqc.tmp /data/post_boot.sh; then
    sync; echo "bloc place en tete de post_boot.sh (copie /data/post_boot.sh.avant-v16)"
  else
    rm -f /data/post_boot.sh.oqc.tmp; echo "ECHEC post_boot.sh non modifie"; exit 3
  fi
fi
ETAPE4
}

# paquet_verifier dossier : les fichiers de la camera sont presents et conformes a SHA256SUMS.
PAQUET_FICHIERS="openqiarad-claude-v20 openqiarad-claude-v20-compact boot.sh qp-setup.sh installer.sh services-cloud.sh reglage.sh"
paquet_verifier() {
  local d=$1 f w n
  [ -f "$d/SHA256SUMS" ] || err "paquet incomplet : $d/SHA256SUMS absent"
  for f in $PAQUET_FICHIERS; do
    [ -s "$d/$f" ] || err "paquet incomplet : $d/$f absent"
    w=$(awk -v n="$f" '$2==n || $2=="*"n {print $1}' "$d/SHA256SUMS")
    [ -n "$w" ] || err "$f absent de SHA256SUMS"
    [ "$(sha256_de "$d/$f")" = "$w" ] || err "empreinte de $f non conforme : paquet abime, le telecharger de nouveau"
  done
  ok "paquet conforme ($(echo $PAQUET_FICHIERS | wc -w | tr -d ' ') fichiers, empreintes verifiees)"
}
sha256_de() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
