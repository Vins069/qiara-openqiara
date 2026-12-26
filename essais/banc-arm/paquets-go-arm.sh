#!/usr/bin/env bash
# paquets-go-arm.sh : les essais Go des paquets critiques, compiles en ARMv7 (comme la camera) et executes par qemu.
#   bash essais/banc-arm/paquets-go-arm.sh [paquet ...]      (sans argument : les 12 ci-dessous ; environ 2 min)
# Il faut Go et qemu-arm-static. Rien n'est ecrit dans le depot. Sans le code C (CGO) : l'AAC et HomeKit n'y sont pas.
# Ce qu'il prouve : pas d'erreur propre au 32 bits (compteurs atomiques mal alignes, entiers trop petits). Ce qu'il ne
# prouve pas : la vitesse ni la memoire de la camera, ni le noyau 4.9 de la camera. Code de sortie : 0 si tout passe.
set -u
DEPOT=$(cd "$(dirname "$0")/../.." && pwd); cd "$DEPOT/openqiara" || exit 2
command -v qemu-arm-static >/dev/null || { echo "qemu-arm-static absent (paquet qemu-user-static)"; exit 2; }
P=("$@"); [ ${#P[@]} -gt 0 ] || P=(internal/alarm internal/bootsh internal/camera internal/charmux internal/config internal/homenet internal/mediahub internal/mqtt internal/qplus internal/radio internal/rtspserver internal/sigupdate)
W=$(mktemp -d "${TMPDIR:-/tmp}/paquets-arm.XXXXXX"); trap 'rm -rf "$W"' EXIT; ko=0
for p in "${P[@]}"; do
  # l'essai est lance depuis le dossier de son paquet : il y lit testdata/ et, pour mqtt, home-assistant/
  if CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go test -c -o "$W/essai" "./$p" > "$W/sortie" 2>&1 \
     && ( cd "$p" && timeout 900 qemu-arm-static "$W/essai" -test.count=1 -test.v > "$W/sortie" 2>&1 ); then
    echo "ok    $p : $(grep -cE '^ *--- PASS' "$W/sortie") reussis, $(grep -cE '^ *--- SKIP' "$W/sortie") ignores"
  else ko=$((ko + 1)); echo "ECHEC $p"; grep -E '^ *--- FAIL|panic|_test.go:|error' "$W/sortie" | head -20 | sed 's/^/      | /'; fi
done
echo "=== ${#P[@]} paquets, $ko echec(s) ==="; [ "$ko" = 0 ]
