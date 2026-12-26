#!/usr/bin/env bash
# suites-pc.sh : 10 des 13 suites de QIARA Plus avec le shell et les commandes de CE PC, sans qemu ni paquet ARM.
#   sudo bash essais/banc-arm/suites-pc.sh [suite ...]      (sans argument : les 10 ; 287 controles, environ 12 min)
# Plus rapide a mettre en place que banc-arm.sh, moins fidele a la camera. test-distribution, test-essai et test-setup
# demandent la racine ARM : banc-arm.sh seulement. Chaque suite a son propre /tmp et ses propres processus.
# Il faut Linux, root, unshare ; le depot hors de /tmp. Code de sortie : 0 si tout passe.
set -u
DEPOT=$(cd "$(dirname "$0")/../.." && pwd)
[ "$(id -u)" = 0 ] || { echo "a lancer en root (sudo)"; exit 2; }
case "$DEPOT/" in /tmp/*) echo "le depot doit etre hors de /tmp"; exit 2;; esac
S=("$@"); [ ${#S[@]} -gt 0 ] || S=(test-audit test-guard test-launch test-ssh test-update test-v5 test-v6 test-v7 test-v8 test-videogone)
T=0; E=0; A=0
for s in "${S[@]}"; do
  o=$(unshare -m -p -f --kill-child --mount-proc bash -c 'mount -t tmpfs tmpfs /tmp && ln -s / /tmp/camroot && timeout -k 5 900 bash "$1"' _ "$DEPOT/qiara-plus/test/$s.sh" 2>&1); c=$?
  # controles joues, ligne par ligne : le total annonce par test-v5 et test-videogone est faux (LISEZ-MOI.md)
  n=$(printf '%s\n' "$o" | grep -cE '^ *ok +:'); k=$(printf '%s\n' "$o" | grep -cE '^ *ECHEC')
  a=$(printf '%s\n' "$o" | sed -n 's/^=== \([0-9]*\) controles.*/\1/p' | tail -n 1); A=$((A + ${a:-0}))
  [ $c = 0 ] && [ -n "$a" ] && [ "$n" != 0 ] || { [ "$k" != 0 ] || k=1; }
  n=$((n + k)); T=$((T + n))
  E=$((E + k)); printf '%-16s %3s controles, %d echec(s)\n' "$s" "$n" "$k"; [ "$k" = 0 ] || printf '%s\n' "$o" | sed 's/^/      | /'
done
echo "=== $T controles, $E echec(s) (287 pour les 10 suites de la V19 ; elles en annoncent $A, soit 271 ou 272) ==="; [ "$E" = 0 ]
