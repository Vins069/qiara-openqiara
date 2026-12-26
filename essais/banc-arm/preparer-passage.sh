#!/usr/bin/env bash
# preparer-passage.sh <dossier> : construit ce qu'il faut au cas passage-versions. Appele par banc-arm.sh, environ 40 s.
# Deux vrais programmes ARM, la V19 publiee (commit fd067cf) et le code de ce depot, avec quatre differences, dans des copies :
#   - la cle publique est celle d'une paire creee ici et jetee avec le dossier : aucune vraie cle n'est lue ni demandee ;
#   - une autorite HTTPS jetable s'ajoute aux vraies, pour que le faux github.com du banc soit cru ;
#   - la premiere verification a lieu 20 s apres le lancement, au lieu de 15 min ;
#   - la video de hlcamd est ecoutee sans choisir l'interface : qemu refuse ce reglage (IP_MULTICAST_IF), le noyau l'accepte.
# Ils portent les numeros 1 et 2, pas 19 et 20 : aucun numero publie n'est utilise. Ils ne doivent jamais quitter le banc.
#   PASSAGE_PRET=<dossier>  y garder ces programmes d'essai, et les reprendre la fois d'apres (mise au point du cas)
#   V19_SOURCES=<dossier>  dossier « openqiara » de la V19, si l'historique git n'est pas la
set -eu
S=${1:?dossier}/passage; D=$(cd "$(dirname "$0")/../.." && pwd); V19=fd067cf
if [ -n "${PASSAGE_PRET:-}" ] && [ -s "$PASSAGE_PRET/web/update.json" ]; then cp -r "$PASSAGE_PRET" "$S"; exit 0; fi
for c in openssl python3; do command -v $c >/dev/null || { echo "$c absent"; exit 2; }; done
mkdir -p "$S/v19" "$S/v20" "$S/web"
if [ -n "${V19_SOURCES:-}" ]; then cp -r "$V19_SOURCES" "$S/v19/openqiara"
else git -C "$D" archive $V19 openqiara | tar -x -C "$S/v19" || { echo "sources de la V19 introuvables ($V19) : V19_SOURCES=<dossier>"; exit 2; }; fi
cp -r "$D/openqiara" "$S/v20/"

# la cle et l'autorite jetables
( cd "$D/openqiara" && CGO_ENABLED=0 go build -buildvcs=false -o "$S/oqsign" ./cmd/oqsign && CGO_ENABLED=0 go build -buildvcs=false -o "$S/feedhlcamd" ./cmd/feedhlcamd )
"$S/oqsign" keygen -no-passphrase -out "$S/cle" > "$S/cle.txt" 2>&1 || "$S/oqsign" keygen -out "$S/cle" > "$S/cle.txt" 2>&1
PUB=$("$S/oqsign" pubkey -key "$S/cle" | grep -oE '[A-Za-z0-9+/]{43}=' | head -n 1); [ -n "$PUB" ]
( cd "$S"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj '/CN=autorite jetable du banc' -keyout ca.key -out ca.pem 2>/dev/null
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -subj '/CN=github.com' -keyout web.key -out web.csr 2>/dev/null
  printf 'subjectAltName=DNS:github.com\n' > web.ext
  openssl x509 -req -in web.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 2 -extfile web.ext -out web.pem 2>/dev/null )
for v in v19 v20; do python3 -I - "$S/$v/openqiara/internal" "$PUB" "$S/ca.pem" <<'PY'
import re, sys
d, pub, ca = sys.argv[1:]
def change(f, motif, par):
    t = open(d + f, encoding='utf-8').read(); t, n = re.subn(motif, lambda _: par, t, flags=re.S)
    if n != 1: sys.exit(f'{f} : {n} endroit(s) au lieu d\'un, preparer-passage.sh est a revoir')
    open(d + f, 'w', encoding='utf-8').write(t)
change('/sigupdate/keys.go', r'var ProductionKeys = \[\]string\{.*?\n\}', 'var ProductionKeys = []string{"%s"}' % pub)
change('/sigupdate/updater.go', r'FirstDelay( *)= 15 \* time\.Minute', 'FirstDelay = 20 * time.Second')
change('/camera/multicast.go', r'net\.ListenMulticastUDP\("udp4", ifi, &net\.UDPAddr\{IP: net\.ParseIP\(MulticastGroup\), Port: port\}\)', 'net.ListenUDP("udp4", &net.UDPAddr{Port: port + 0*ifi.Index})')
open(d + '/ota/cacert.pem', 'a', encoding='utf-8').write('\nbanc\n' + open(ca).read())
PY
done
# chacun avec la recette et le Go de sa version ; caches a part, jetes ensuite
G19=$(awk '$1 == "toolchain" {print $2}' "$S/v19/openqiara/go.mod"); G20=$(awk '$1 == "toolchain" {print $2}' "$S/v20/openqiara/go.mod")
( mkdir "$S/t19"; TMPDIR=$S/t19 GOCACHE=$S/t19/go ZIG_GLOBAL_CACHE_DIR=$S/t19/zg ZIG_LOCAL_CACHE_DIR=$S/t19/zl GOTOOLCHAIN=$G19 sh "$S/v19/openqiara/scripts/build-arm.sh" v19 2026-12-24 "$S/programme-v19" 1 > "$S/v19.txt" 2>&1 ) & a=$!
( mkdir "$S/t20"; TMPDIR=$S/t20 GOTOOLCHAIN=$G20 sh "$S/v20/openqiara/scripts/build-arm.sh" v20 2026-12-25 "$S/web/openqiarad-claude-v20" 2 > "$S/v20.txt" 2>&1 ) & b=$!
wait $a || { cat "$S/v19.txt"; exit 2; }; wait $b || { cat "$S/v20.txt"; exit 2; }
rm -rf "$S/t19" "$S/t20" "$S/v19" "$S/v20"
"$S/oqsign" sign -key "$S/cle" -in "$S/web/openqiarad-claude-v20" -version v0.1.0-rc.23-claude-v20 -seq 2 -outdir "$S/web" > /dev/null
rm -f "$S/cle" "$S/ca.key"
if [ -n "${PASSAGE_PRET:-}" ]; then mkdir -p "$PASSAGE_PRET" && cp -r "$S/." "$PASSAGE_PRET/"; fi
