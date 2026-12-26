#!/usr/bin/env bash
# essais-scripts.sh : essais des scripts qui tournent SUR la camera (etapes de mettre-a-niveau.sh envoyees par SSH,
# installer.sh), dans une camera simulee. Aucune camera n'est contactee : le « ssh » est un faux, qui execute la
# commande sur place avec le shell de la camera.
#   sudo bash essais/scripts-camera/essais-scripts.sh [cas ...]        (sans argument : tous les cas de cas/)
# Il faut Linux, root, util-linux (unshare), Go (pour le faux openqiarad), python3 ; BusyBox si possible (variable BUSYBOX, ou
# « busybox » dans le PATH, complet : paquet busybox-static) : les cas sont alors joues avec le shell ash et les
# commandes de BusyBox, comme sur la camera, puis avec dash et avec bash en mode POSIX. Sans BusyBox, seuls dash et bash sont joues, et c'est dit.
# La camera simulee : espace de montage et de processus prive ; /data de 20 Mio ; /media ; /tmp de 16 Mio monte
# « noexec » comme sur la camera (releve du 24/12/2026) ; pas de commande « timeout » (idem) ; le dossier de l'ordinateur
# est /pc. Aucun reseau (unshare -n) : l'outil interroge la page de la camera a l'adresse de configuration.txt, qui peut
# etre celle d'un vrai appareil de la maison ; les cas qui ont besoin de la page la remplacent par un faux. Les attentes de installer.sh sont divisees par 5 (faux « sleep »). Code de sortie : 0 si tout passe.
# « CONNU <constat> » : defaut de la V19 constate et pas encore corrige ; il ne compte ni dans les essais ni dans les
# echecs, sauf avec OQ_DEFAUTS=stricts, ou il est un echec (preuve « vu echouer avant la correction »).
# BANC_VERBEUX=1 : toute la sortie de chaque cas ; BANC_SORTIES=<dossier> : les sorties y sont gardees.
set -u
ICI=$(cd "$(dirname "$0")" && pwd); DEPOT=$(cd "$ICI/../.." && pwd)
[ "$(id -u)" = 0 ] || { echo "a lancer en root (sudo) : il faut monter des systemes de fichiers prives"; exit 2; }
command -v unshare >/dev/null || { echo "unshare absent (paquet util-linux)"; exit 2; }
W=$(mktemp -d "${TMPDIR:-/tmp}/banc-scripts.XXXXXX"); trap 'rm -rf "$W"' EXIT
BB=${BUSYBOX:-$(command -v busybox 2>/dev/null || true)}
SHELLS="bash"; command -v dash >/dev/null && SHELLS="dash bash"
if [ -n "$BB" ] && [ -x "$BB" ]; then SHELLS="ash $SHELLS"
else BB=""; echo "ATTENTION : BusyBox introuvable, le shell de la camera (ash) n'est pas joue (BUSYBOX=/chemin/busybox)"; fi

# --- le faux openqiarad (ancien ou V20, qui tient en marche ou non), et les deux paquets d'essai (scripts du depot)
( cd "$ICI/faux" && for m in tient meurt; do for v in ancien v20; do
    GOFLAGS=-mod=mod CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.mode=$m -X main.version=$v" -o "$W/faux-$v-$m" . || exit 1
  done; done ) || { echo "construction du faux openqiarad impossible (Go ?)"; exit 2; }
paquet() { # paquet <dossier> <tient|meurt> : paquet dont la V20 tient en marche, ou non
  local p=$1; mkdir -p "$p/camera"
  cp "$DEPOT/installation/"*.sh "$DEPOT/installation/configuration.txt" "$p/"
  cp "$DEPOT/camera/oqc/"*.sh "$DEPOT/qiara-plus/dist/qp-setup.sh" "$p/camera/"
  cp "$DEPOT/openqiara/scripts/camera_boot.sh" "$p/camera/boot.sh"
  cp "$W/faux-v20-$2" "$p/camera/openqiarad-claude-v20"; { cat "$W/faux-v20-$2"; printf compact; } > "$p/camera/openqiarad-claude-v20-compact"
  chmod 755 "$p/camera/"*; ( cd "$p/camera" && sha256sum * > SHA256SUMS )
}
paquet "$W/paquets/tient" tient; paquet "$W/paquets/meurt" meurt
mkdir -p "$W/depot"; cp "$DEPOT/openqiara/internal/bootsh/bootsh.go" "$W/depot/"   # liste des boot.sh publies, cote Go
mkdir -p "$W/depot/scripts"; cp "$DEPOT/openqiara/scripts/"{deploy,install_boot,configure,camera_boot}.sh "$W/depot/scripts/"   # scripts du projet d'origine

# --- commandes de la camera : celles de BusyBox (avec ash), jamais « timeout » ; faux uname, reboot, sleep, ssh
mkdir -p "$W/bin" "$W/bbin"
if [ -n "$BB" ]; then
  cp "$BB" "$W/bbin/busybox"
  # un BusyBox reduit au seul shell (certaines distributions) : ash est joue, mais avec les commandes de cette machine
  APPLETS=$("$BB" --list 2>/dev/null) || APPLETS=""
  [ -n "$APPLETS" ] || echo "ATTENTION : ce BusyBox ne fournit que le shell : les commandes (find, du, cmp...) sont celles de cette machine"
  for a in $APPLETS; do case "$a" in timeout|reboot|uname|sleep|sh|ash|bash|chroot|unshare|mount|umount|busybox) ;; *) ln -s busybox "$W/bbin/$a";; esac; done
fi
# « sh » sur la camera : son shell (installer.sh est lance par « sh /media/oqc/installer.sh »)
printf '#!/bin/bash\nexec /banc/bin/shcam "$@"\n' > "$W/bin/sh"
printf '#!/bin/sh\necho "sh: timeout: not found" >&2\nexit 127\n' > "$W/bin/timeout"
printf '#!/bin/sh\n[ "$1" = -m ] && { echo armv7l; exit 0; }\nexec %s "$@"\n' "$(command -v uname)" > "$W/bin/uname"
printf '#!/bin/sh\necho "reboot $*" >> /tmp/banc/appels\nexit 0\n' > "$W/bin/reboot"
# sommeil 5 fois plus court (les ages de processus, eux, restent mesures en temps reel)
printf '#!/bin/sh\nexec %s "$(%s -v n="$1" '"'"'BEGIN{printf "%%.2f", n/5}'"'"')"\n' "$(command -v sleep)" "$(command -v awk)" > "$W/bin/sleep"
cat > "$W/bin/ssh" <<'EOS'
#!/bin/bash
# faux ssh : la « camera » est cette machine simulee ; la commande est executee par le shell de la camera
while [ $# -gt 0 ]; do case "$1" in -i|-o|-p) shift 2;; root@*) shift; break;; *) shift;; esac; done
[ -e /tmp/banc/ssh-coupe ] && { echo "ssh: connect to host camera port 22: Connection refused" >&2; exit 255; }
exec /banc/bin/shcam -c "$*"
EOS
cat > "$W/bin/shcam" <<'EOS'
#!/bin/bash
# le shell de la camera (CAMSH = ash, dash ou bash), avec les commandes de la camera.
# BusyBox ash execute ses propres commandes sans consulter le PATH : les faux du banc (pas de « timeout », uname,
# reboot, sleep accelere, et ceux qu'un cas ajoute par « fausse ») lui sont donnes comme fonctions, en prelude.
case "$CAMSH" in
  ash)
    P='timeout() { echo "sh: timeout: not found" >&2; return 127; }
uname() { if [ "$1" = -m ]; then echo armv7l; else /banc/bbin/busybox uname "$@"; fi; }
sleep() { /banc/bin/sleep "$@"; }
reboot() { /banc/bin/reboot "$@"; }
sh() { /banc/bin/sh "$@"; }
[ -f /banc/prelude-cas.sh ] && . /banc/prelude-cas.sh
'
    export PATH=/banc/bin:/banc/bbin:$PATH
    case "${1:-}" in
      -c) shift; c=$1; shift; exec /banc/bbin/busybox ash -c "$P$c" "$@";;
      -*) exec /banc/bbin/busybox ash "$@";;
      *)  exec /banc/bbin/busybox ash -c "$P"'f=$1; shift; . "$f"' ash "$@";;
    esac;;
  dash) exec dash "$@";;
  *)    exec bash --posix "$@";;
esac
EOS
chmod 755 "$W/bin/"*

CAS=("$@"); [ ${#CAS[@]} -gt 0 ] || { for f in "$ICI"/cas/*.sh; do CAS+=("$(basename "$f" .sh)"); done; }
un() { # un <cas> <shell> : joue un cas dans une camera simulee neuve ; sortie dans $W/sorties/<cas>-<shell>.txt
  local cas=$1 sh=$2 R=$W/racine-$1-$2
  CAMSH=$sh unshare -m -p -n -f bash -c '
    set -e; R=$1; W=$2; ICI=$3; CAS=$4
    mkdir -p "$R"; mount -t tmpfs tmpfs "$R"
    for d in /*; do n=${d#/}
      case "$n" in usr|bin|sbin|lib|lib32|lib64|libx32|etc|nix|opt|snap) ;; *) continue;; esac
      if [ -L "$d" ]; then cp -P "$d" "$R/$n"; elif [ -d "$d" ]; then mkdir "$R/$n"; mount --rbind "$d" "$R/$n"; fi
    done
    mkdir -p "$R/proc" "$R/dev" "$R/sys" "$R/tmp" "$R/data" "$R/media" "$R/pc" "$R/banc" "$R/root" "$R/var/run"
    mount -t proc proc "$R/proc"; mount --rbind /dev "$R/dev"
    mount -t tmpfs -o size=16m,noexec tmpfs "$R/tmp"; mount -t tmpfs -o size=20m tmpfs "$R/data"; mount -t tmpfs -o size=300m tmpfs "$R/media"
    mount -t tmpfs tmpfs "$R/pc"; mount -t tmpfs tmpfs "$R/banc"
    cp -r "$W/bin" "$W/bbin" "$W/paquets" "$W/depot" "$ICI/boot-publies" "$R/banc/"; cp "$W"/faux-* "$R/banc/"; cp "$ICI/commun.sh" "$ICI/../interrompre.py" "$R/banc/"; cp "$ICI/cas/$CAS.sh" "$R/banc/cas.sh"
    mkdir -p "$R/tmp/banc"
    exec chroot "$R" /usr/bin/env -i PATH=/banc/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root CAMSH="$CAMSH" bash /banc/cas.sh
  ' _ "$R" "$W" "$ICI" "$cas" > "$W/sorties/$cas-$sh.txt" 2>&1
  echo "code=$?" >> "$W/sorties/$cas-$sh.txt"
}
mkdir -p "$W/sorties"
for c in "${CAS[@]}"; do [ -f "$ICI/cas/$c.sh" ] || { echo "cas inconnu : $c"; exit 2; }; for s in $SHELLS; do un "$c" "$s" & done; done; wait
T=0; E=0; D=0
for c in "${CAS[@]}"; do for s in $SHELLS; do
  f=$W/sorties/$c-$s.txt; echo "== $c, shell de la camera : $s"
  grep -E '^(ok   |ECHEC|CONNU)' "$f" | sed 's/^/  /'
  n=$(grep -c '^ok   ' "$f"); k=$(grep -c '^ECHEC' "$f"); T=$((T + n + k)); E=$((E + k)); D=$((D + $(grep -c '^CONNU' "$f")))
  # un cas qui s'arrete avant sa fin, ou qui ne controle rien, est un echec
  if ! grep -q '^code=0$' "$f" || ! grep -q '^FIN$' "$f" || [ "$n" = 0 ]; then E=$((E + 1)); T=$((T + 1)); echo "  ECHEC le cas ne s'est pas deroule jusqu'au bout"; fi
  if [ "$k" != 0 ] || ! grep -q '^FIN$' "$f" || [ -n "${BANC_VERBEUX:-}" ]; then sed 's/^/      | /' "$f"; fi
done; done
if [ -n "${BANC_SORTIES:-}" ]; then mkdir -p "$BANC_SORTIES" && cp "$W/sorties/"* "$BANC_SORTIES/"; fi
[ "$D" = 0 ] || echo "(en plus : $D defaut(s) connu(s) de la V19, pas encore corriges)"
if [ "${OQ_DEFAUTS:-}" = stricts ]; then T=$((T + D)); E=$((E + D)); fi
echo "=== $T essais, $E echec(s) (shells : $SHELLS) ==="; [ "$E" = 0 ]
