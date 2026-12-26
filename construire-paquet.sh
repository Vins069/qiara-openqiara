#!/bin/sh
# construire-paquet.sh : fabrique le paquet pret a l'emploi « OpenQIARA-Claude-V20 » (dossier + archive zip).
#   sh construire-paquet.sh [date AAAA-MM-JJ] [seq]  sortie : build/paquet/OpenQIARA-Claude-V20/ (dossier de travail), puis
#                                                   paquet/OpenQIARA-Claude-V20.zip et son empreinte (versionnes)
# Etapes : compilation reproductible du binaire ARM (Go et zig controles par openqiara/scripts/build-arm.sh), version
# compacte (UPX 4.2.2), outils QIARA Plus (qiara-plus/build.sh), assemblage, empreintes, zip (outils/zip-identique.sh), puis
# controle du zip contre les sources (outils/verifier-paquet.sh).
# Prerequis : go, python3 -m ziglang, upx 4.2.2, zip 3.0, unzip. Une autre version d'upx ou de zip compresserait autrement :
# le script s'arrete. OQ_TOOLCHAIN_LIBRE=1 passe outre (essais seulement, jamais pour publier).
# La date entre dans le binaire et dans le zip : sans argument, c'est celle de la V20 (DATE_VERSION), pas celle du jour,
# pour que « sh construire-paquet.sh » seul redonne le paquet publie, a l'octet pres.
# seq = numero de mise a jour signee du binaire (« seq » de update.json), 20 par defaut. Un numero ne designe qu'un seul
# programme : avant la publication, une construction porte le numero 0 (« sh construire-paquet.sh 2026-12-25 0 »). C'est un
# paquet d'ESSAI, le controle final le dit ; il ne se publie pas.
# Le depot doit etre propre (tout valide dans git) : le paquet publie est celui d'un commit, pas d'un etat intermediaire.
# Pour un paquet tire d'un depot en cours de modification : PAQUET_ESSAI=1 ; il reste dans build/paquet et le dossier
# paquet/ n'est pas touche.
set -e
ICI=$(cd "$(dirname "$0")" && pwd)
N=20; DATE_VERSION=2026-12-25   # la version et sa date : ici et dans outils/verifier-paquet.sh
NOM=OpenQIARA-Claude-V$N; PROG=openqiarad-claude-v$N
DATE=${1:-$DATE_VERSION}
SEQ=${2:-$N}
case "$SEQ" in 0|"$N") ;; *) echo "numero attendu : $N, ou 0 pour un essai (lu : $SEQ)" >&2; exit 1;; esac
case "$DATE" in [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]) ;; *) echo "date attendue sous la forme AAAA-MM-JJ (lu : $DATE)" >&2; exit 1;; esac
ESSAI=${PAQUET_ESSAI:-0}
if [ "$ESSAI" != 1 ] && command -v git >/dev/null 2>&1 && git -C "$ICI" rev-parse --git-dir >/dev/null 2>&1; then
  sale=$(git -C "$ICI" status --porcelain -- . ':!paquet' | head -n 5)
  if [ -n "$sale" ]; then
    echo "depot non propre : le paquet publie doit sortir d'un commit. Valider d'abord, ou PAQUET_ESSAI=1 pour un paquet d'essai." >&2
    echo "$sale" >&2; exit 1
  fi
fi
if [ "${OQ_TOOLCHAIN_LIBRE:-0}" != 1 ]; then
  UV=$(upx --version 2>/dev/null | head -n 1); [ "$UV" = "upx 4.2.2" ] || { echo "upx 4.2.2 attendu, trouve : ${UV:-absent}" >&2; exit 1; }
  zip -v 2>/dev/null | grep -q '^This is Zip 3\.0 ' || { echo "zip 3.0 (Info-ZIP) attendu" >&2; exit 1; }
fi
# la version de Go du projet (go.mod), meme si celle de la machine est plus recente
if [ -z "${GOTOOLCHAIN:-}" ]; then GOTOOLCHAIN=$(awk '/^toolchain /{print $2}' "$ICI/openqiara/go.mod"); export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"; fi
OUT=$ICI/build/paquet/$NOM
rm -rf "$ICI/build/paquet"; mkdir -p "$OUT/camera" "$OUT/home-assistant"
echo "== binaire ARM (date $DATE, seq $SEQ)"
sh "$ICI/openqiara/scripts/build-arm.sh" "v$N" "$DATE" "$OUT/camera/$PROG" "$SEQ"
cp "$OUT/camera/$PROG" "$OUT/camera/$PROG-compact"
env -u UPX upx -q --best --lzma "$OUT/camera/$PROG-compact" >/dev/null
echo "== QIARA Plus v10"
sh "$ICI/qiara-plus/build.sh" >/dev/null
cp "$ICI/qiara-plus/dist/qp-setup.sh" "$OUT/camera/"
echo "== scripts"
cp "$ICI/openqiara/scripts/camera_boot.sh" "$OUT/camera/boot.sh"
cp "$ICI/camera/oqc/installer.sh" "$ICI/camera/oqc/services-cloud.sh" "$ICI/camera/oqc/reglage.sh" "$OUT/camera/"
chmod 755 "$OUT/camera/"*
# boot.sh est un script bash (c'est bash -n qui le controle sur la camera) ; les autres sont lus par le sh de la camera
bash -n "$OUT/camera/boot.sh" || { echo "syntaxe : boot.sh" >&2; exit 1; }
for f in "$OUT/camera/"*.sh; do [ "$f" = "$OUT/camera/boot.sh" ] || sh -n "$f" || { echo "syntaxe : $f" >&2; exit 1; }; done
# un fichier manquant arrete la construction (plus de copie « || true »)
cp "$ICI/installation/configuration.txt" "$ICI/installation/commun.sh" "$ICI/installation/wifi.sh" "$ICI/installation/preparer-carte-sd.sh" "$ICI/installation/mettre-a-niveau.sh" "$OUT/"
cp "$ICI/installation/Mettre-a-niveau.ps1" "$ICI/installation/Preparer-carte-SD.ps1" "$OUT/"
chmod 755 "$OUT/preparer-carte-sd.sh" "$OUT/mettre-a-niveau.sh"
for f in commun.sh wifi.sh preparer-carte-sd.sh mettre-a-niveau.sh; do bash -n "$OUT/$f" || { echo "syntaxe : $f" >&2; exit 1; }; done
cp -r "$ICI/home-assistant/." "$OUT/home-assistant/"
cp "$ICI/LISEZ-MOI.md" "$ICI/LICENSE" "$OUT/"
( cd "$OUT/camera" && LC_ALL=C && export LC_ALL && sha256sum * | grep -v ' SHA256SUMS$' > SHA256SUMS )
( cd "$OUT" && find . -type f ! -name SHA256SUMS-PAQUET | LC_ALL=C sort | xargs sha256sum > SHA256SUMS-PAQUET )
sh "$ICI/outils/zip-identique.sh" "$OUT" "$DATE" "$ICI/build/paquet/$NOM.zip"
( cd "$ICI/build/paquet" && sha256sum "$NOM.zip" > "$NOM.zip.sha256" )
echo "== controle du zip contre les sources"
sh "$ICI/outils/verifier-paquet.sh" "$ICI" "$ICI/build/paquet/$NOM.zip" || { echo "le zip ne correspond pas aux sources : il n'est PAS copie dans paquet/" >&2; exit 1; }
echo "== paquet"
ls -la "$OUT" "$OUT/camera"
if [ "$ESSAI" = 1 ]; then
  echo "PAQUET D'ESSAI (PAQUET_ESSAI=1) : $ICI/build/paquet/$NOM.zip ; paquet/ n'est pas touche"
else
  mkdir -p "$ICI/paquet"
  cp "$ICI/build/paquet/$NOM.zip" "$ICI/build/paquet/$NOM.zip.sha256" "$ICI/paquet/"
  ( cd "$ICI/paquet" && sha256sum -c $NOM.zip.sha256 >/dev/null ) || { echo "copie du zip dans paquet/ abimee" >&2; exit 1; }
  [ "$SEQ" != 0 ] || echo "PAQUET D'ESSAI (numero 0) dans paquet/ : a refaire au numero $N avant toute publication"
  if command -v git >/dev/null 2>&1 && git -C "$ICI" rev-parse HEAD >/dev/null 2>&1; then echo "construit depuis le commit $(git -C "$ICI" rev-parse HEAD)"; fi
fi
sha256sum "$ICI/build/paquet/$NOM.zip"
sha256sum "$OUT/camera/$PROG" "$OUT/camera/boot.sh"
