#!/usr/bin/env bash
# controle-textes-et-windows.sh : controles sans camera ni Windows, en plus de essais/simulateur-windows/controle-statique.sh.
#   bash essais/scripts-camera/controle-textes-et-windows.sh
# Les scripts PowerShell sont relus, pas executes : le simulateur (essais/simulateur-windows) reste le seul essai d'execution.
set -u
DEPOT=$(cd "$(dirname "$0")/../.." && pwd); I=$DEPOT/installation; n=0; ko=0
bon() { n=$((n + 1)); if eval "$2"; then echo "  ok    $1"; else ko=$((ko + 1)); echo "  ECHEC $1"; fi; }
code() { sed 's/\r$//' "$I/$1" | grep -v '^ *#'; }   # sans les lignes de commentaire
ligne() { code Preparer-carte-SD.ps1 | grep -nE -- "$1" | "$2" -n 1 | cut -d: -f1; }
echo "== S-27 : configuration temporaire (mots de passe) et chemins avec crochets sous Windows"
for f in Mettre-a-niveau.ps1 Preparer-carte-SD.ps1; do
  bon "$f : Test-Path, Get-Content, Set-Content et Remove-Item avec -LiteralPath" '! code $f | grep -E "\b(Test-Path|Get-Content|Set-Content|Remove-Item) " | grep -oE "(Test-Path|Get-Content|Set-Content|Remove-Item) +[^ ]+" | grep -vq -- "-LiteralPath"'
done
t=$(ligne '^try \{' head); w=$(ligne 'Set-Content -LiteralPath \$tmp' head); f=$(ligne '^finally \{' tail); e=$(ligne '^ *Remove-Item -LiteralPath \$tmp, \$tmpReseaux' tail)
bon "Preparer-carte-SD.ps1 : la copie de la configuration est ecrite dans un « try » (lignes ${t:-?} < ${w:-?})" '[ -n "$t" ] && [ -n "$w" ] && [ "$t" -lt "$w" ]'
bon "Preparer-carte-SD.ps1 : le dernier « finally » l'efface (lignes ${f:-?} < ${e:-?})" '[ -n "$f" ] && [ -n "$e" ] && [ "$f" -lt "$e" ] && [ "$w" -lt "$f" ]'
echo "== P-22 : le zip ne contient pas de README, seulement LISEZ-MOI.md"
bon "aucun message des outils ne renvoie au README" '! grep -rn "README" "$I" "$DEPOT/camera/oqc"'
for titre in $(grep -rhoE "LISEZ-MOI(\.md)?, « [^»]+ »" "$I" | sed 's/.*« //; s/ »//; s/ /_/g' | sort -u); do titre=${titre//_/ }
  bon "le passage cite existe dans LISEZ-MOI.md : « $titre »" 'grep -qF "$titre" "$DEPOT/LISEZ-MOI.md"'; done
bon "au moins un passage est cite" 'grep -rqE "LISEZ-MOI(\.md)?, « " "$I"'
echo "== S-14 : --remplacer n'existe pas dans l'outil Windows"
bon "le message qui conseille --remplacer le dit, et cite l'outil Windows a utiliser" 'l=$(grep "err .*--remplacer" "$I/preparer-carte-sd.sh"); echo "$l" | grep -q "Windows" && echo "$l" | grep -q "Mettre-a-niveau.ps1"'
echo "== P-09 : le chiffrement (TLS) de MQTT ne se regle pas dans la page"
bon "configuration.txt ne renvoie pas a l'interface web pour TLS" '! grep -A1 "TLS" "$I/configuration.txt" | grep -q "a regler ensuite dans l.interface web"'
bon "configuration.txt dit ou il se regle, avec une adresse qui marche sans le depot" 'grep -A3 "TLS" "$I/configuration.txt" | grep -q "/data/openqiara.json" && grep -A3 "TLS" "$I/configuration.txt" | grep -q "https://github.com/.*docs/mqtt.md"'
echo "=== $n controles, $ko echec(s) ==="; [ "$ko" = 0 ]
