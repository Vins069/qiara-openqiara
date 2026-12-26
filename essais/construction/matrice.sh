#!/usr/bin/env bash
# matrice.sh : le programme de la camera se reconstruit-il a l'octet pres, n'importe ou ? (constats G-09 et X-06)
#   bash essais/construction/matrice.sh [dossier de sortie]     environ 1 min sur 16 coeurs, 10 min sur 2
# Quatre constructions : 2 dossiers de sources x 2 dossiers de zig, chacune avec des caches vides et son propre dossier
# temporaire. Il faut une seule empreinte, et aucun chemin de cette machine dans le programme.
# Trois d'entre elles ont un poste mal regle : un go.work au-dessus du second dossier de sources, GO_EXTLINK_ENABLED=0 pour
# s1-z2. Ces reglages doivent rester sans effet (R8-01). Puis deux constructions interrompues, l'une comme par un terminal
# qu'on ferme, l'autre par TERM : rien ne doit rester dans le dossier temporaire (R8-02).
# Construction d'essai : numero 0, jamais a livrer. Rien n'est ecrit dans le depot. Prerequis : ceux de build-arm.sh, readelf.
#   MATRICE_JOBS=<n>  constructions menees de front (defaut : 1 pour 8 coeurs, 4 au plus ; 2 Go de memoire libre chacune)
#   MATRICE_REF=<empreinte>  empreinte obtenue sur une autre machine avec le meme commit : elle doit etre retrouvee
# Code de sortie : 0 si tout passe.
# shellcheck disable=SC2016,SC2034  # les conditions sont evaluees par bon()
set -u
DEPOT=$(cd "$(dirname "$0")/../.." && pwd)
for c in go python3 readelf sha256sum; do command -v $c >/dev/null || { echo "$c absent"; exit 2; }; done
ZIG=$(python3 -c 'import ziglang, os; print(os.path.dirname(ziglang.__file__))') || { echo "zig absent (pip install ziglang==0.17.0)"; exit 2; }
W=$(mktemp -d "${TMPDIR:-/var/tmp}/matrice.XXXXXX") || exit 2; trap 'rm -rf "${W:?}"' EXIT
SORTIE=${1:-$W/sortie}; mkdir -p "$SORTIE" || exit 2; SORTIE=$(cd "$SORTIE" && pwd)
C=$(nproc); J=${MATRICE_JOBS:-$((C / 8))}; [ "$J" -ge 1 ] || J=1; [ "$J" -le 4 ] || J=4
n=0; ko=0
bon() { n=$((n + 1)); if eval "$2"; then echo "  ok : $1"; else ko=$((ko + 1)); echo "  ECHEC : $1"; fi; }

# deux dossiers de sources et deux de zig, de longueurs differentes ; des copies, car zig suit les liens
S1=$W/a; S2=$W/un/autre/dossier-de-sources; Z1=$W/z; Z2=$W/ailleurs/python/dist-packages
for s in "$S1" "$S2"; do mkdir -p "$s" && cp -r "$DEPOT/openqiara" "$s/" || exit 2; done
for z in "$Z1" "$Z2"; do mkdir -p "$z" && cp -r "$ZIG" "$z/ziglang" || exit 2; done

# go.work : un simple reglage d'execution, sans telechargement ; pris en compte, il change deja le programme
printf 'go %s\n\nuse ./openqiara\n\ngodebug default=go1.21\n' "$(awk '$1 == "go" {print $2}' "$DEPOT/openqiara/go.mod")" > "$S2/go.work"

construire() { # construire <nom> <sources> <zig>
  local t=$W/tmp-$1 r=(); mkdir -p "$t"; [ "$1" != s1-z2 ] || r=(GO_EXTLINK_ENABLED=0)
  env TMPDIR="$t" GOCACHE="$t/go" ZIG_GLOBAL_CACHE_DIR="$t/zg" ZIG_LOCAL_CACHE_DIR="$t/zl" GOMAXPROCS=$((C / J)) PYTHONPATH="$3" "${r[@]}" \
    sh "$2/openqiara/scripts/build-arm.sh" essai 2026-01-01 "$SORTIE/programme-$1" 0 > "$W/$1.txt" 2>&1 || echo "construction $1 ratee" >> "$W/$1.txt"
  rm -rf "$t"
}
interrompre() { # interrompre <signal> : l'envoie a tout le groupe, comme un terminal, une fois la compilation en route
  local t=$W/int-$1 p i vu=non code; mkdir -p "$t"
  TMPDIR="$t" GOMAXPROCS=$((C / J)) PYTHONPATH="$Z1" setsid env --default-signal=HUP,TERM \
    sh "$S1/openqiara/scripts/build-arm.sh" essai 2026-01-01 "$W/int-$1.programme" 0 > "$W/int-$1.txt" 2>&1 & p=$!
  for ((i = 0; i < 600; i++)); do
    [ -z "$(find "$t" -type d -path '*/go-build*/b*' -print -quit 2>/dev/null)" ] || { vu=oui; break; }
    kill -0 $p 2>/dev/null || break; sleep 0.1
  done
  sleep 2; kill -s "$1" -- "-$p" 2>/dev/null; { wait $p; } 2>/dev/null; code=$?
  echo "$vu $code $(find "$t" -mindepth 1 -maxdepth 1 -printf '%f ')" > "$W/int-$1.bilan"
}
for x in "s1-z1 $S1 $Z1" "s1-z2 $S1 $Z2" "s2-z1 $S2 $Z1" "s2-z2 $S2 $Z2"; do
  while [ "$(jobs -rp | wc -l)" -ge "$J" ]; do sleep 0.5; done
  # shellcheck disable=SC2086  # trois mots voulus
  construire $x &
done; wait
interrompre HUP & interrompre TERM & wait
cd "$SORTIE" || exit 2
for x in s1-z1 s1-z2 s2-z1 s2-z2; do
  if [ -s "programme-$x" ]; then echo "  $(sha256sum "programme-$x")  $(stat -c %s "programme-$x") octets"; else tail -n 5 "$W/$x.txt"; fi
done
E=$(sha256sum programme-s?-z? 2>/dev/null | cut -d' ' -f1 | sort -u)
bon "quatre constructions" '[ "$(ls programme-s?-z? 2>/dev/null | wc -l)" = 4 ]'
bon "une seule empreinte" '[ "$(echo "$E" | wc -w)" = 1 ]'
[ -z "${MATRICE_REF:-}" ] || bon "la meme que sur l'autre machine" '[ "$E" = "$MATRICE_REF" ]'
P=programme-s1-z1
bon "programme ARM 32 bits" 'readelf -h $P 2>/dev/null | grep -q "Machine: *ARM"'
# les informations de mise au point sont compressees : un chemin s'y cache sans que grep le voie, d'ou le controle des sections
bon "ni informations de mise au point, ni table de symboles, ni identifiant de construction" '[ -s $P ] && ! readelf -SW $P | grep -qE "\.debug_|\.zdebug_|\.symtab|\.note\.gnu\.build-id|\.note\.go\.buildid"'
bon "aucun chemin de cette machine" '[ -s $P ] && ! grep -aqF -e "$W" -e "$HOME" -e "$DEPOT" -e "$ZIG" -e dist-packages -e site-packages -e zigcc $P'
for s in HUP TERM; do
  read -r vu code reste < "$W/int-$s.bilan"; [ -z "$reste" ] || echo "  $s : reste $reste($(du -sm "$W/int-$s" | cut -f1) Mo)"
  bon "construction interrompue par $s : arretee en route, sans programme" '[ "$vu" = oui ] && [ "$code" != 0 ] && [ ! -e "$W/int-$s.programme" ]'
  bon "construction interrompue par $s : aucun reste" '[ -z "$reste" ]'
done
echo "=== $n controles, $ko echec(s) ==="; [ "$ko" = 0 ]
