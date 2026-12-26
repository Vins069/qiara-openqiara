#!/usr/bin/env bash
# banc-demon.sh : le vrai openqiarad en entier, dans une camera simulee. Aucune camera n'est contactee.
#   sudo bash essais/banc-demon/banc-demon.sh [cas ...]          (sans argument : tous les cas de cas/)
# Il faut Linux, root, util-linux (unshare), iproute2 (ip), Go et Python 3.8 ou plus.
#   OPENQIARAD=<fichier>        essayer ce programme-la (construit pour ce PC) au lieu de construire celui du depot
#   OPENQIARAD_AVANT=<fichier>  version precedente, pour le cas passage-versions (defaut : le meme programme)
#   OQ_DEFAUTS=stricts          les defauts connus de la V19 comptent comme des echecs
#   BANC_VERBEUX=1              tout le journal de chaque cas ; BANC_SORTIES=<dossier> : les journaux y sont gardes
#   BANC_JOBS=<n>               cas joues en meme temps (defaut 2)
# Mode d'emploi, ce que le banc simule et ce qu'il ne prouve pas : LISEZ-MOI.md. Code de sortie : 0 si tout passe.
set -u
ICI=$(cd "$(dirname "$0")" && pwd); DEPOT=$(cd "$ICI/../.." && pwd)
[ "$(id -u)" = 0 ] || { echo "a lancer en root (sudo) : il faut un espace reseau et des montages prives"; exit 2; }
for c in unshare ip go python3; do command -v $c >/dev/null || { echo "$c absent"; exit 2; }; done
W=$(mktemp -d "${TMPDIR:-/tmp}/banc-demon.XXXXXX"); trap 'rm -rf "$W"' EXIT
mkdir -p "$W/banc/bin" "$W/sorties" "$W/racines"
# --- les programmes : openqiarad (PC), le faux microcontroleur et le faux flux de hlcamd
( cd "$DEPOT/openqiara" && export CGO_ENABLED=0
  [ -n "${OPENQIARAD:-}" ] || go build -buildvcs=false -trimpath -ldflags "-X main.version=banc-claude" -o "$W/banc/openqiarad" ./cmd/openqiarad || exit 1
  go build -buildvcs=false -trimpath -o "$W/banc/bancmcu" ./cmd/bancmcu && go build -buildvcs=false -trimpath -o "$W/banc/feedhlcamd" ./cmd/feedhlcamd
) || { echo "construction impossible"; exit 2; }
if [ -n "${OPENQIARAD:-}" ]; then cp "$OPENQIARAD" "$W/banc/openqiarad" || exit 2; fi
cp "${OPENQIARAD_AVANT:-$W/banc/openqiarad}" "$W/banc/openqiarad-avant" || exit 2
chmod 755 "$W/banc/"*
cp "$ICI/banc.py" "$W/banc/"
base64 -d < "$DEPOT/openqiara/internal/camera/fakehlcamd/testdata/h265-testsrc.b64" > "$W/banc/h265.bin" || exit 2
# --- commandes de la camera appelees par openqiarad : leur appel est note, rien n'est fait
# fbxbusctl : /tmp/banc/bus.lent = secondes d'attente, /tmp/banc/bus.panne = echec (hlcamd absent)
printf '#!/bin/sh\necho "fbxupstartctl $*" >> /tmp/banc/appels\n' > "$W/banc/bin/fbxupstartctl"
printf '#!/bin/sh\necho "fbxbusctl $*" >> /tmp/banc/appels\n[ -s /tmp/banc/bus.lent ] && sleep "$(cat /tmp/banc/bus.lent)"\n[ -e /tmp/banc/bus.panne ] && { echo "no such destination"; exit 1; }\nexit 0\n' > "$W/banc/bin/fbxbusctl"
printf '#!/bin/sh\necho "reboot $*" >> /tmp/banc/appels\n' > "$W/banc/bin/reboot"
chmod 755 "$W/banc/bin/"*

un() { # un <cas> : joue un cas dans une camera simulee neuve
  local cas=$1 R=$W/racines/$1
  unshare -m -n -p -f --kill-child bash -c '
    set -e; R=$1; W=$2; CAS=$3
    mkdir -p "$R"; mount -t tmpfs tmpfs "$R"
    for d in /*; do n=${d#/}
      case "$n" in usr|bin|sbin|lib|lib32|lib64|libx32|etc|nix|opt|snap) ;; *) continue;; esac
      if [ -L "$d" ]; then cp -P "$d" "$R/$n"; elif [ -d "$d" ]; then mkdir "$R/$n"; mount --rbind "$d" "$R/$n"; fi
    done
    mkdir -p "$R/proc" "$R/dev" "$R/sys" "$R/tmp" "$R/data" "$R/media" "$R/banc" "$R/root" "$R/var/run"
    mount -t proc proc "$R/proc"; mount --rbind /dev "$R/dev"; mount -t sysfs sysfs "$R/sys"
    mount -t tmpfs -o size=20m tmpfs "$R/data"; mount -t tmpfs tmpfs "$R/tmp"
    cp -r "$W/banc/." "$R/banc/"; cp "$CAS" "$R/banc/cas.py"; mkdir -p "$R/tmp/banc"
    # reseau de la maison : ssv0 (192.168.1.20), et une adresse de l exterieur (203.0.113.9) que la machine peut
    # prendre comme source sans qu elle soit celle d une interface (openqiarad la juge donc exterieure)
    ip link set lo up; ip link set lo multicast on
    ip link add ssv0 type bridge 2>/dev/null || ip link add ssv0 type dummy
    ip addr add 192.168.1.20/24 dev ssv0; ip link set ssv0 up
    ip route add local 203.0.113.0/24 dev lo
    exec chroot "$R" /usr/bin/env -i PATH=/banc/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root PYTHONDONTWRITEBYTECODE=1 PYTHONPATH=/banc timeout -k 5 280 python3 /banc/cas.py
  ' _ "$R" "$W" "$ICI/cas/$cas.py" > "$W/sorties/$cas.txt" 2>&1
  echo "code=$?" >> "$W/sorties/$cas.txt"
}
CAS=("$@"); [ ${#CAS[@]} -gt 0 ] || { for f in "$ICI"/cas/*.py; do CAS+=("$(basename "$f" .py)"); done; }
for c in "${CAS[@]}"; do [ -f "$ICI/cas/$c.py" ] || { echo "cas inconnu : $c"; exit 2; }; done
for c in "${CAS[@]}"; do
  while [ "$(jobs -rp | wc -l)" -ge "${BANC_JOBS:-2}" ]; do sleep 0.2; done
  un "$c" &
done; wait
T=0; E=0; D=0
for c in "${CAS[@]}"; do
  f=$W/sorties/$c.txt; echo "== $c"
  grep -E '^(ok   |ECHEC|CONNU)' "$f" | sed 's/^/  /'
  n=$(grep -c '^ok   ' "$f"); k=$(grep -c '^ECHEC' "$f"); d=$(grep -c '^CONNU' "$f"); T=$((T + n + k + d)); E=$((E + k)); D=$((D + d))
  if ! grep -q '^code=0$' "$f" || ! grep -q '^FIN$' "$f" || [ $((n + d)) = 0 ]; then E=$((E + 1)); T=$((T + 1)); k=1; echo "  ECHEC le cas ne s'est pas deroule jusqu'au bout"; fi
  if [ "$k" != 0 ] || [ -n "${BANC_VERBEUX:-}" ]; then sed 's/^/      | /' "$f"; fi
done
if [ -n "${BANC_SORTIES:-}" ]; then mkdir -p "$BANC_SORTIES" && cp "$W/sorties/"* "$BANC_SORTIES/"; fi
if [ "${OQ_DEFAUTS:-}" = stricts ]; then E=$((E + D)); echo "(OQ_DEFAUTS=stricts : les defauts connus comptent comme des echecs)"; fi
echo "=== $T controles, $E echec(s), $D defaut(s) connu(s) de la V19 ==="; [ "$E" = 0 ]
