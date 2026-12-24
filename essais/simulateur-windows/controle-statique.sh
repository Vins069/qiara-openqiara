#!/usr/bin/env bash
# controle-statique.sh : controle, sans Windows, des deux scripts PowerShell de l'installation (audit E2-13).
#   bash essais/simulateur-windows/controle-statique.sh
# Ce qu'il regarde, pour installation/Mettre-a-niveau.ps1 et installation/Preparer-carte-SD.ps1 :
#   - UTF-8 avec marque d'ordre des octets et fins de ligne CRLF (Windows PowerShell 5.1 lit sinon les accents de travers) ;
#   - aucune ecriture propre a PowerShell 7 (« ?? », « ?. », « ? : », « && » et « || » entre commandes) ;
#   - accolades et parentheses equilibrees ;
#   - un chemin que WSL ne sait pas traduire (dossier sur un partage reseau) donne un message, pas une erreur brute :
#     wslpath n'est appele que par la fonction Chemin-Wsl, et plus aucun « .Trim() » ne suit directement Wsl-Texte ;
#   - une distribution WSL par defaut sans bash (celle de Docker Desktop) est reconnue avant tout autre appel a WSL,
#     avec la marche a suivre ;
#   - Mettre-a-niveau.ps1 transmet l'option --alarme-armee (audit E2-15).
# Si « pwsh » (PowerShell 7) est installe, chaque script est en plus lu par l'analyseur de PowerShell. Ce n'est pas un
# essai sous Windows PowerShell 5.1 : le simulateur (Simulateur-Windows.ps1) reste le seul essai d'execution.
set -u
ICI=$(cd "$(dirname "$0")" && pwd); DEPOT=$(cd "$ICI/../.." && pwd)
n=0; ko=0
bon() { n=$((n + 1)); echo "  ok    $1"; }
mauvais() { n=$((n + 1)); ko=$((ko + 1)); echo "  ECHEC $1"; }
verifie() { if eval "$2"; then bon "$1"; else mauvais "$1"; fi; }   # verifie <nom> <condition>
for nom in Mettre-a-niveau.ps1 Preparer-carte-SD.ps1; do
  f=$DEPOT/installation/$nom; echo "== $nom"
  [ -f "$f" ] || { mauvais "$nom absent"; continue; }
  verifie "UTF-8 avec marque d'ordre des octets" '[ "$(head -c 3 "$f" | od -An -tx1 | tr -d " ")" = efbbbf ]'
  verifie "toutes les lignes finissent par CRLF" '[ "$(LC_ALL=C grep -c "$(printf "\r")\$" "$f")" = "$(wc -l < "$f" | tr -d " ")" ]'
  # le code seul : sans le bloc C# (entre @'"'"' et '"'"'@), sans les commentaires, sans les chaines entre guillemets
  code=$(sed 's/\r$//' "$f" | sed '1s/^\xef\xbb\xbf//' | awk '/@\x27$/{print; bloc=1; next} bloc && /^\x27@/{bloc=0} !bloc' \
    | sed -e 's/"[^"]*"/""/g' -e "s/'[^']*'/''/g" -e 's/#.*$//')
  verifie "pas d'operateur « ?? » ni « ?. » (PowerShell 7)" '! printf "%s\n" "$code" | grep -qE "\?\?|\?\.[A-Za-z]"'
  verifie "pas d'operateur ternaire « ? : » (PowerShell 7)" '! printf "%s\n" "$code" | grep -qE "[^|] \? .* : "'
  verifie "pas de « && » ni de « || » entre commandes (PowerShell 7)" '! printf "%s\n" "$code" | grep -qE "&&|\|\|"'
  for paire in '{}' '()'; do
    o=$(printf '%s' "$code" | tr -cd "${paire:0:1}" | wc -c); c=$(printf '%s' "$code" | tr -cd "${paire:1:1}" | wc -c)
    verifie "« ${paire:0:1} » et « ${paire:1:1} » equilibres ($o, $c)" '[ "$o" = "$c" ]'
  done
  brut=$(sed 's/\r$//' "$f")
  verifie "fonction Chemin-Wsl presente" 'printf "%s\n" "$brut" | grep -q "^function Chemin-Wsl"'
  verifie "wslpath appele seulement par Chemin-Wsl" '[ "$(printf "%s\n" "$brut" | grep -v "^ *#" | grep -c "wslpath")" = 1 ]'
  verifie "plus de « .Trim() » directement sur la sortie de Wsl-Texte" '! printf "%s\n" "$brut" | grep -v "^ *#" | grep -qE "Wsl-Texte[^|]*\)+\.Trim\(\)"'
  verifie "chemin non traduit : message qui dit quoi faire (partage reseau, disque C:)" 'printf "%s\n" "$brut" | grep -q "partage reseau" && printf "%s\n" "$brut" | grep -q "disque C:"'
  verifie "chaque chemin traduit est controle (Arret ou throw si vide)" '[ "$(printf "%s\n" "$brut" | grep -v "^ *#" | grep -c "= Chemin-Wsl ")" = "$(printf "%s\n" "$brut" | grep -v "^ *#" | grep -cE "(Arret|throw) \(Chemin-Refuse ")" ]'
  # bash controle avant le premier autre appel a WSL
  l1=$(printf '%s\n' "$brut" | grep -n -- "-e bash -c true" | head -n 1 | cut -d: -f1)
  l2=$(printf '%s\n' "$brut" | grep -nE "^[^#]*(Wsl-Texte|wsl\.exe) -" | grep -v "function " | grep -v wslpath | grep -v -- "-e bash -c true" | head -n 1 | cut -d: -f1)
  verifie "distribution sans bash : controle fait avant tout autre appel a WSL (lignes ${l1:-?} et ${l2:-?})" '[ -n "$l1" ] && [ -n "$l2" ] && [ "$l1" -lt "$l2" ]'
  verifie "distribution sans bash : le message cite Docker Desktop et « wsl --set-default »" 'printf "%s\n" "$brut" | grep "Docker Desktop" | grep -q "wsl --set-default"'
  if command -v pwsh >/dev/null 2>&1; then
    verifie "lu sans erreur par l'analyseur de PowerShell (pwsh)" 'pwsh -NoProfile -NonInteractive -Command "\$e = \$null; [void][System.Management.Automation.Language.Parser]::ParseFile(\$args[0], [ref]\$null, [ref]\$e); if (\$e.Count) { \$e | ForEach-Object { Write-Host \$_ }; exit 1 }" "$f"'
  else echo "  --    pwsh absent : analyse par PowerShell non faite"; fi
done
f=$DEPOT/installation/Mettre-a-niveau.ps1
verifie "Mettre-a-niveau.ps1 : -AlarmeArmee transmet --alarme-armee" 'grep -q "AlarmeArmee) { \$opts += .--alarme-armee" "$f"'
echo "=== $n controles, $ko echec(s) ==="; [ "$ko" = 0 ]
