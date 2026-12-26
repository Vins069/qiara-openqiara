#!/bin/sh
# zip-identique.sh : zip d'un dossier, toujours le meme a l'octet pres pour le meme contenu (constat S-22).
#   sh outils/zip-identique.sh <dossier> <date AAAA-MM-JJ> <sortie.zip>
# Un zip garde la date, les droits et l'ordre de ses fichiers : ils sont fixes ici, dans <dossier> lui-meme. Date donnee,
# a 0 h UTC ; dossiers, scripts .sh et programmes openqiarad-* en 755, le reste en 644 ; liste triee sans tenir compte de
# la langue. Zip 3.0 (Info-ZIP) attendu : une autre version peut compresser autrement. Lance par construire-paquet.sh.
set -e
D=${1:?dossier}; DATE=${2:?date}; Z=${3:?sortie}
case "$Z" in /*) ;; *) Z=$(pwd)/$Z;; esac
unset ZIPOPT ZIP
cd "$(dirname "$D")"; N=$(basename "$D")
find "$N" -type d -exec chmod 755 {} +
find "$N" -type f -exec chmod 644 {} +
find "$N" -type f \( -name '*.sh' -o -name 'openqiarad-*' \) -exec chmod 755 {} +
find "$N" -exec touch -h -d "${DATE}T00:00:00Z" {} +
rm -f "$Z"
find "$N" | LC_ALL=C sort | TZ=UTC zip -q -X -@ "$Z"
