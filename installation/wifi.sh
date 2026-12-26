# wifi.sh : controle du nom du Wi-Fi, diagnostic d'une carte et correction du Wi-Fi (bash 3.2 et suivants).
# Charge par preparer-carte-sd.sh, apres commun.sh. Rien ici n'affiche le mot de passe du Wi-Fi.
#
# Liste des reseaux captes par l'ordinateur : une ligne par point d'acces, « nom en hexadecimal » « frequence en MHz ».
#   Windows : fichier ecrit par Preparer-carte-SD.ps1 (--reseaux) ; Linux : nmcli ; macOS : pas de liste (commande retiree par Apple).

attention() { printf '  ATTENTION  %s\n' "$*"; }
# affichable : un nom de reseau vient des ondes, donc de n'importe qui : aucun caractere de commande vers le terminal
affichable() { printf '%s' "$1" | LC_ALL=C tr -d '\000-\037\177'; }
en_hexa() { printf '%s' "$1" | od -An -v -tx1 | tr -d ' \n'; }
de_hexa() { printf "$(printf '%s' "$1" | sed 's/../\\x&/g')"; }
octets() { printf '%s' "$1" | wc -c | tr -d ' '; }

# reseaux_lire sortie : « hexa bandes » par reseau, bandes = 2 (2,4 GHz), 5 (5 ou 6 GHz) ou 25 ; rend 1 si rien n'est connu
reseaux_lire() {
  local brut=$TMP/reseaux.brut
  : > "$brut"
  if [ -n "${RESEAUX:-}" ]; then
    [ -f "$RESEAUX" ] && LC_ALL=C tr -d '\r' < "$RESEAUX" > "$brut"
  elif command -v nmcli >/dev/null 2>&1; then
    nmcli -t -f SSID-HEX,FREQ dev wifi list 2>/dev/null | sed 's/:/ /; s/ MHz$//' > "$brut" || true
  fi
  LC_ALL=C awk 'NF>=2 && length($1)%2==0 && length($1)<=64 && $1 !~ /[^0-9A-Fa-f]/ && $1 !~ /^(00)+$/ && $2 ~ /^[0-9]+$/ {
      h=tolower($1); if ($2<2500) d[h]=1; else c[h]=1; t[h]=1 }
    END { for (h in t) print h, (h in d ? "2" : "") (h in c ? "5" : "") }' "$brut" | sort > "$1"
  [ -s "$1" ]
}

# simplifier : minuscules, sans espace, tiret, point ni apostrophe, accents courants retires (comparaison seulement)
simplifier() {
  printf '%s' "$1" | LC_ALL=C sed "s/é/e/g;s/è/e/g;s/ê/e/g;s/ë/e/g;s/É/e/g;s/È/e/g;s/à/a/g;s/â/a/g;s/À/a/g;s/ç/c/g;s/ô/o/g;s/ö/o/g;s/î/i/g;s/ï/i/g;s/ù/u/g;s/û/u/g;s/ü/u/g;s/’//g;s/‘//g;s/ //g" \
    | LC_ALL=C tr 'A-Z' 'a-z' | LC_ALL=C tr -d " \t'\"._-"
}
# distance a b : nombre de caracteres a changer, ajouter ou retirer pour passer de l'un a l'autre
distance() {
  A="$1" B="$2" LC_ALL=C awk 'BEGIN { a=ENVIRON["A"]; b=ENVIRON["B"]; n=length(a); m=length(b)
    for (j=0;j<=m;j++) p[j]=j
    for (i=1;i<=n;i++) { q[0]=i
      for (j=1;j<=m;j++) { x=p[j-1]+(substr(a,i,1)!=substr(b,j,1)); if (p[j]+1<x) x=p[j]+1; if (q[j-1]+1<x) x=q[j-1]+1; q[j]=x }
      for (j=0;j<=m;j++) p[j]=q[j] }
    print p[m] }'
}

# wifi_controler nom : compare aux reseaux captes. Pose WIFI_ETAT (vu, 5ghz, proche, absent, inconnu) et WIFI_PROCHE.
# Ce controle avertit ; il ne bloque jamais (reseau cache, ordinateur sans Wi-Fi ou trop loin de la box).
wifi_controler() {
  local nom=$1 h l b autre s sn d mieux=99 liste=$TMP/reseaux.liste
  WIFI_PROCHE=""; WIFI_ETAT=inconnu
  case "$nom" in ' '*|*' ') attention "le nom du Wi-Fi commence ou finit par un espace : « $(affichable "$nom") »";; esac
  if ! reseaux_lire "$liste"; then
    info "nom du Wi-Fi non controle : cet ordinateur ne donne pas la liste des reseaux. Le relire lettre par lettre : « $(affichable "$nom") » ($(octets "$nom") octets)"
    return 0
  fi
  h=$(en_hexa "$nom")
  b=$(awk -v h="$h" '$1==h {print $2}' "$liste")
  case "$b" in
    2*) WIFI_ETAT=vu; ok "Wi-Fi « $(affichable "$nom") » capte par cet ordinateur en 2,4 GHz"; return 0;;
    5)  WIFI_ETAT=5ghz
        attention "« $(affichable "$nom") » n'est capte qu'en 5 GHz, et la camera ne connait que le 2,4 GHz : activer le 2,4 GHz sur la box"; return 0;;
  esac
  s=$(simplifier "$nom")
  while read -r l b; do
    [ "$b" = 5 ] && continue
    autre=$(de_hexa "$l"); [ "$(affichable "$autre")" = "$autre" ] || continue
    sn=$(simplifier "$autre"); d=$(distance "$s" "$sn")
    # nom court : seuls les espaces, majuscules ou accents peuvent differer ; sinon deux caracteres d'ecart au plus
    if [ "$d" -gt 2 ] || { [ ${#s} -lt 5 ] && [ "$d" -gt 0 ]; }; then continue; fi
    if [ "$d" -lt "$mieux" ]; then mieux=$d; WIFI_PROCHE=$autre; fi
  done < "$liste"
  if [ -n "$WIFI_PROCHE" ]; then
    WIFI_ETAT=proche
    attention "« $(affichable "$nom") » n'est pas capte, mais « $WIFI_PROCHE » l'est. Le nom doit etre identique : majuscules, espaces et tirets comptent"
    return 0
  fi
  WIFI_ETAT=absent
  attention "« $(affichable "$nom") » n'est pas capte par cet ordinateur : nom errone, reseau cache, ou box trop loin"
  msg "             Reseaux captes en 2,4 GHz :"
  awk '$2 ~ /^2/ {print $1}' "$liste" | head -15 | while read -r l; do msg "               « $(affichable "$(de_hexa "$l")") »"; done
}

# wifi_proposer : propose le nom voisin. Reponse vide = nom garde : « Livebox-A1B3 » peut etre la box du voisin.
wifi_proposer() {
  local r=""
  [ "$WIFI_ETAT" = proche ] && [ "$OUI" != 1 ] && [ "$ESSAI" != 1 ] || return 0
  printf 'Utiliser « %s » (seulement si c'"'"'est bien votre reseau) ? [o/N] ' "$WIFI_PROCHE"; read -r r || r=""
  case "$r" in
    [oOyY]*) WIFI_SSID=$WIFI_PROCHE; WIFI_ETAT=vu; ok "nom retenu : « $WIFI_SSID » (a corriger aussi dans configuration.txt)";;
    *) info "nom garde : « $(affichable "$WIFI_SSID") »";;
  esac
}
wifi_rappel() {
  case "$WIFI_ETAT" in
    vu) msg "Wi-Fi qui sera ecrit : « $(affichable "$WIFI_SSID") »";;
    inconnu) msg "Wi-Fi qui sera ecrit : « $(affichable "$WIFI_SSID") » (non controle)";;
    5ghz) msg "Wi-Fi qui sera ecrit : « $(affichable "$WIFI_SSID") » (ATTENTION : capte seulement en 5 GHz)";;
    *) msg "Wi-Fi qui sera ecrit : « $(affichable "$WIFI_SSID") » (ATTENTION : non capte par cet ordinateur)";;
  esac
}

lire_carte() { "$DEBUGFS" -R "dump $2 $3" "$1" >/dev/null 2>&1 || true; [ -s "$3" ]; }   # partition chemin sortie

# ---------------------------------------------------------------- --diagnostic : la carte n'est jamais modifiee
carte_diagnostic() {
  local img=$TMP/data.img log=$TMP/boot_wifi.log nom="" np ip="" rapport verdict
  # copie de /data : le journal ext4 (camera debranchee sans arret) est rejoue sur la copie, pas sur la carte
  dd if="$P2" of="$img" bs=1048576 2>/dev/null || err "lecture de $P2 impossible"
  "$E2FSCK" -fy "$img" >/dev/null 2>&1 || true
  existe "$img" /openqiara.json || err "cette carte n'a pas encore ete preparee pour OpenQiara : lancer l'outil sans l'option de diagnostic"
  lire_carte "$img" /wifi_ssid "$TMP/d.ssid" && nom=$(cat "$TMP/d.ssid")
  np=0; lire_carte "$img" /wifi_pass "$TMP/d.pass" && np=$(wc -c < "$TMP/d.pass" | tr -d ' '); rm -f "$TMP/d.pass"
  rapport="$PWD/diagnostic-carte-$(date +%Y%m%d-%H%M%S).txt"
  {
    msg "=== diagnostic de la carte ==="
    msg "Wi-Fi inscrit sur la carte : « $(affichable "$nom") » ($(octets "$nom") octets) ; mot de passe de $np caracteres"
    if [ -z "$nom" ]; then verdict="aucun nom de Wi-Fi sur la carte"
      msg "RESULTAT : $verdict. Remplir configuration.txt, puis corriger le Wi-Fi de la carte."
    elif ! lire_carte "$img" /boot_wifi.log "$log"; then
      msg "RESULTAT : la camera n'a laisse aucun journal depuis la preparation de la carte."
      msg "  Elle n'a pas demarre sur cette carte : carte mal enfoncee, alimentation, ou camera debranchee trop tot."
    elif grep -q '^FAIL: ssv0' "$log"; then
      # le journal de boot.sh n'attend la puce qu'une minute (audit E2-14) : le message le dit, pour ne pas conclure trop vite
      msg "RESULTAT : la puce Wi-Fi de la camera n'avait pas demarre pendant la premiere minute apres l'allumage (le journal"
      msg "  n'observe que cette premiere minute). Le nom et le mot de passe ne sont pas en cause."
      msg "  Debrancher la camera 30 s, la rebrancher, attendre 3 min, puis refaire ce diagnostic."
      msg "  Si la camera repond pourtant sur le reseau, la puce a demarre plus tard : il n'y a rien a corriger."
    else
      ip=$(sed -n '/^--- final state/,$ s/^ *inet \([0-9.]*\).*/\1/p' "$log" | head -1)
      case "$ip" in 169.254.*) ip="";; esac
      if [ -n "$ip" ]; then
        msg "RESULTAT : le Wi-Fi fonctionnait au dernier demarrage. Adresse de la camera : $ip"
        msg "  Ouvrir http://$ip ; si elle repond mais manque dans Home Assistant, verifier l'adresse et le compte MQTT."
      elif ! grep -q '^=== end ===' "$log"; then
        msg "RESULTAT : journal incomplet, la camera a ete debranchee trop tot."
        msg "  La laisser branchee au moins 3 min, puis refaire ce diagnostic."
      else
        msg "RESULTAT : la camera a cherche le Wi-Fi sans obtenir d'adresse pendant les deux premieres minutes (le journal"
        msg "  ne regarde pas au-dela). Causes, de la plus courante a la plus rare :"
        msg "  1. nom du Wi-Fi inexact (majuscules, espaces, tirets) ;"
        msg "  2. mot de passe inexact ;"
        msg "  3. reseau en 5 GHz seulement, ou en WPA3 seulement (choisir WPA2 sur la box) ;"
        msg "  4. camera trop loin de la box, ou box qui filtre les nouveaux appareils."
      fi
    fi
    if [ "$np" -lt 8 ] || [ "$np" -gt 64 ]; then attention "un mot de passe WPA2 fait de 8 a 63 caracteres, celui de la carte en fait $np"; fi
    if [ -n "$nom" ] && [ -z "$ip" ]; then msg "Comparaison avec les reseaux captes ici :"; wifi_controler "$nom"; fi
    if lire_carte "$P3" /oqc/etat "$TMP/d.etat"; then msg "Avancement de l'installation : $(affichable "$(head -c 200 "$TMP/d.etat" | tr '\n' ' ')")"; fi
    if [ -s "$log" ]; then
      msg ""; msg "--- journal du dernier demarrage (adresses materielles masquees) ---"
      LC_ALL=C tr -d '\000-\010\013-\037\177' < "$log" | sed -E 's/([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}/xx:xx:xx:xx:xx:xx/g'
    fi
  } > "$rapport"
  [ -n "${SUDO_UID:-}" ] && [ "$SUDO_UID" != 0 ] && chown "$SUDO_UID:${SUDO_GID:-$SUDO_UID}" "$rapport" 2>/dev/null || true
  sed '/^--- journal du dernier demarrage/,$d' "$rapport"
  msg "La carte n'a pas ete modifiee. Rapport complet, sans mot de passe : $rapport"
}

# ---------------------------------------------------------------- --wifi-seul : nom et mot de passe, rien d'autre
carte_wifi_seul() {
  local sauv r ancien="" f rc
  existe "$P2" /openqiara.json || err "cette carte n'a pas encore ete preparee pour OpenQiara : lancer l'outil sans l'option de correction du Wi-Fi"
  lire_carte "$P2" /wifi_ssid "$TMP/a.ssid" && ancien=$(cat "$TMP/a.ssid")
  msg "Wi-Fi actuel de la carte : « $(affichable "$ancien") »"
  wifi_controler "$WIFI_SSID"; wifi_proposer; wifi_rappel
  if [ "$ESSAI" = 1 ]; then msg "=== essai : rien n'a ete ecrit ==="; return 0; fi
  if [ "$OUI" != 1 ]; then
    printf 'Remplacer le nom et le mot de passe du Wi-Fi (rien d'"'"'autre ne change). Continuer ? [o/N] '; read -r r || r=""
    case "$r" in [oOyY]*) ;; *) msg "abandon, rien n'a ete ecrit"; return 1;; esac
  fi
  sauv="$PWD/sauvegarde-carte-$(date +%Y%m%d-%H%M%S)"; ( umask 077; mkdir -p "$sauv" )
  dd if="$P2" of="$sauv/data-p2.img" bs=1048576 2>/dev/null || err "sauvegarde de $P2 impossible : rien n'a ete ecrit"
  chmod 600 "$sauv/data-p2.img"
  cmp -s "$P2" "$sauv/data-p2.img" || err "sauvegarde relue differente de la carte : rien n'a ete ecrit"
  [ -n "${SUDO_UID:-}" ] && [ "$SUDO_UID" != 0 ] && chown -R "$SUDO_UID:${SUDO_GID:-$SUDO_UID}" "$sauv" 2>/dev/null || true
  ok "sauvegarde : $sauv"
  printf '%s' "$WIFI_SSID" > "$TMP/wifi_ssid"; ( umask 077; printf '%s' "$WIFI_PASS" > "$TMP/wifi_pass" )
  signaux_ignorer   # deux petits fichiers, quelques secondes : l'ecriture ne s'arrete pas entre les deux
  rc=0; "$E2FSCK" -fy "$P2" >/dev/null 2>&1 || rc=$?     # rejoue le journal d'une camera debranchee sans arret
  if [ "$rc" -le 2 ]; then
    rc=0
    { for f in wifi_ssid wifi_pass; do printf 'rm /%s\nwrite %s %s\nset_inode_field %s uid 0\nset_inode_field %s gid 0\n' $f "$TMP/$f" $f $f $f; done
      printf 'set_inode_field wifi_ssid mode 0100644\nset_inode_field wifi_pass mode 0100600\n'; } | "$DEBUGFS" -w "$P2" >/dev/null 2>&1 || rc=9
    for f in wifi_ssid wifi_pass; do
      "$DEBUGFS" -R "dump /$f $TMP/relu.$f" "$P2" >/dev/null 2>&1; cmp -s "$TMP/$f" "$TMP/relu.$f" || rc=9
    done
    "$E2FSCK" -fn "$P2" >/dev/null 2>&1 || rc=9
  fi
  if [ "$rc" != 0 ]; then
    if image_vers_p2 "$sauv/data-p2.img"; then err "ecriture impossible ; la carte a ete remise dans son etat de depart"; fi
    err "ecriture impossible, et la carte n'a pas pu etre remise en etat : sauvegarde dans $sauv"
  fi
  sync
  ok "Wi-Fi ecrit et relu : « $(affichable "$WIFI_SSID") »"
  msg "=== Wi-Fi corrige ==="
  msg "Remettre la carte dans la camera et la brancher. L'installation reprend seule."
}
