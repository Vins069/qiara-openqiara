#!/bin/sh
# construire-paquet.sh : fabrique le paquet pret a l'emploi « OpenQIARA-Claude-V19 » (dossier + archive zip).
#   sh construire-paquet.sh [date AAAA-MM-JJ] [seq]  sortie : build/paquet/OpenQIARA-Claude-V19/ (dossier de travail), puis
#                                                   paquet/OpenQIARA-Claude-V19.zip et son empreinte (versionnes)
# Etapes : compilation reproductible du binaire ARM (Go 1.26.12, zig 0.17.0), version compacte (UPX 4), outils QIARA Plus
# (qiara-plus/build.sh), assemblage, empreintes, puis controle du zip contre les sources (outils/verifier-paquet.sh).
# Prerequis : go, python3 -m ziglang, upx, zip, unzip.
# La date entre dans le binaire : sans argument, c'est celle de la publication de la V19 (DATE_V19), pas celle du jour,
# pour que « sh construire-paquet.sh » seul redonne le binaire publie, a l'octet pres.
# Le depot doit etre propre (tout valide dans git) : le paquet publie est celui d'un commit, pas d'un etat intermediaire.
# Pour un paquet d'essai depuis un depot en cours de modification : PAQUET_ESSAI=1 ; il reste dans build/paquet et le
# dossier paquet/ n'est pas touche.
set -e
ICI=$(cd "$(dirname "$0")" && pwd)
DATE_V19=2026-12-24
DATE=${1:-$DATE_V19}
SEQ=${2:-19}   # numero de mise a jour signee du binaire (« seq » de update.json) ; 0 = construction non signee
case "$DATE" in [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]) ;; *) echo "date attendue sous la forme AAAA-MM-JJ (lu : $DATE)" >&2; exit 1;; esac
ESSAI=${PAQUET_ESSAI:-0}
if [ "$ESSAI" != 1 ] && command -v git >/dev/null 2>&1 && git -C "$ICI" rev-parse --git-dir >/dev/null 2>&1; then
  sale=$(git -C "$ICI" status --porcelain -- . ':!paquet' | head -n 5)
  if [ -n "$sale" ]; then
    echo "depot non propre : le paquet publie doit sortir d'un commit. Valider d'abord, ou PAQUET_ESSAI=1 pour un paquet d'essai." >&2
    echo "$sale" >&2; exit 1
  fi
fi
OUT=$ICI/build/paquet/OpenQIARA-Claude-V19
rm -rf "$ICI/build/paquet"; mkdir -p "$OUT/camera" "$OUT/home-assistant"
echo "== binaire ARM (date $DATE, seq $SEQ)"
sh "$ICI/openqiara/scripts/build-arm.sh" v19 "$DATE" "$OUT/camera/openqiarad-claude-v19" "$SEQ"
cp "$OUT/camera/openqiarad-claude-v19" "$OUT/camera/openqiarad-claude-v19-compact"
upx -q --best --lzma "$OUT/camera/openqiarad-claude-v19-compact" >/dev/null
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
( cd "$OUT/camera" && sha256sum * | grep -v ' SHA256SUMS$' > SHA256SUMS )
( cd "$OUT" && find . -type f ! -name SHA256SUMS-PAQUET | sort | xargs sha256sum > SHA256SUMS-PAQUET )
( cd "$ICI/build/paquet" && rm -f OpenQIARA-Claude-V19.zip && zip -qr -X OpenQIARA-Claude-V19.zip OpenQIARA-Claude-V19 && sha256sum OpenQIARA-Claude-V19.zip > OpenQIARA-Claude-V19.zip.sha256 )
echo "== controle du zip contre les sources"
sh "$ICI/outils/verifier-paquet.sh" "$ICI" "$ICI/build/paquet/OpenQIARA-Claude-V19.zip" || { echo "le zip ne correspond pas aux sources : il n'est PAS copie dans paquet/" >&2; exit 1; }
echo "== paquet"
ls -la "$OUT" "$OUT/camera"
if [ "$ESSAI" = 1 ]; then
  echo "PAQUET D'ESSAI (PAQUET_ESSAI=1) : $ICI/build/paquet/OpenQIARA-Claude-V19.zip ; paquet/ n'est pas touche"
else
  mkdir -p "$ICI/paquet"
  cp "$ICI/build/paquet/OpenQIARA-Claude-V19.zip" "$ICI/build/paquet/OpenQIARA-Claude-V19.zip.sha256" "$ICI/paquet/"
  ( cd "$ICI/paquet" && sha256sum -c OpenQIARA-Claude-V19.zip.sha256 >/dev/null ) || { echo "copie du zip dans paquet/ abimee" >&2; exit 1; }
  if command -v git >/dev/null 2>&1 && git -C "$ICI" rev-parse HEAD >/dev/null 2>&1; then echo "construit depuis le commit $(git -C "$ICI" rev-parse HEAD)"; fi
fi
sha256sum "$ICI/build/paquet/OpenQIARA-Claude-V19.zip"
sha256sum "$OUT/camera/openqiarad-claude-v19" "$OUT/camera/boot.sh"
