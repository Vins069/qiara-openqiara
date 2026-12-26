# R5-03 : troisieme echec alors que la camera n'a plus de programme (le binaire d'origine n'a pas pu etre remis : carte
# usee ou pleine). L'installeur est le seul a pouvoir le remettre : il doit encore etre lance au demarrage suivant.
. /banc/commun.sh
suivant() { if [ -e /media/oqc/A-INSTALLER ] || [ -e /media/oqc/A-VERIFIER ]; then installeur; else echo "(l'installeur n'est plus lance)"; fi; }   # ce que fait le bloc de post_boot.sh
pc tient; camera_base; demarrer; ORIG=$(empreinte /data/openqiarad)
echo "--- V20 qui ne tient pas, deux echecs deja comptes, remise du binaire d'origine en panne"
deposer meurt; echo 2 > /media/oqc/essais-installation
fausse cp 'case "$*" in *openqiarad-avant-v16*/data/openqiarad*) exit 1;; esac; exec /usr/bin/cp "$@"'
installeur; vraie cp; echo "etat : $(etat)"; ls /media/oqc
bon "essai valable : plus de programme sur la camera" '[ ! -s /data/openqiarad ]'
bon "l'installeur sera encore lance au demarrage" '[ -e /media/oqc/A-INSTALLER ]'
bon "l'etat ne dit pas que l'installation est arretee, mais que le programme reste a remettre" '! etat | grep -q arretee && etat | grep -q "^echec" && etat | grep -q "programme de la camera" && etat | grep -q "prochain demarrage"'
echo "--- demarrage suivant, la carte accepte de nouveau les ecritures"
suivant; echo "etat : $(etat)"
attendre_programme
bon "le binaire d'origine est remis et tourne" '[ "$(empreinte /data/openqiarad)" = "$ORIG" ] && en_marche'
bon "l'installation est alors close, elle n'est pas rejouee a chaque demarrage" '[ ! -e /media/oqc/A-INSTALLER ] && etat | grep -q "binaire d'"'"'origine a ete remis"'
OQC_SUIVI_MAX=1 niveau 'o\n'
bon "l'outil peut etre relance" 'dit "installation lancee" && [ ! -e /media/oqc/essais-installation ]'
for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done
echo FIN
