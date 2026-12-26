# S-16 : l'installeur ne redemarre plus la camera pendant que l'alarme est armee. Il attend le desarmement, 24 h au plus,
# et le dit. Le redemarrage reste immediat si l'alarme est desarmee, si son etat est inconnu, ou avec --alarme-armee.
. /banc/commun.sh
alarme() { printf '{\n  "state": "%s",\n  "previous_state": "disarmed"\n}' "$1" > /data/openqiara_alarm.json; }
redemarrages() { grep -c reboot /tmp/banc/appels 2>/dev/null; }
attendre() { local i=0; while ! eval "$1" && [ $i -lt "$2" ]; do dormir 0.5; i=$((i + 1)); done; eval "$1"; }
fond() { rm -f /tmp/banc/appels /media/oqc/installation.log; cam "sh /media/oqc/installer.sh auto" > /pc/sortie 2>&1 & ip=$!; }
journal() { grep -q -- "$1" /media/oqc/installation.log; }
camera_base; demarrer; pc tient
echo "--- par l'outil : alarme armee pendant l'installation, puis desarmee"
( attendre '[ "$(etat)" = attente-demarrage ]' 400; alarme armed_away ) &
niveau 'o\n' & ni=$!
attendre '[ "$(etat)" = attente-desarmement ]' 500
bon "alarme armee : l'installeur attend, et l'ecrit dans son etat" '[ "$(etat)" = attente-desarmement ] && [ "$(redemarrages)" != 1 ]'
bon "l'installation est notee comme faite : une coupure pendant l'attente ne la rejoue pas" '[ ! -e /media/oqc/A-INSTALLER ] && [ -e /media/oqc/A-VERIFIER ]'
dormir 20
bon "toujours armee : toujours pas de redemarrage" '[ "$(redemarrages)" != 1 ]'
bon "l'outil l'explique a l'utilisateur" 'dit "attend que l'"'"'alarme soit desarmee"'
bon "R5-05, l'outil dit aussi qu'apres 24 h la camera redemarre meme armee" 'grep "24 h" /pc/sortie | grep -q "meme armee"'
cp /pc/sortie /pc/sortie-suivi; niveau 'o\n'; grep ERREUR /pc/sortie
bon "R5-05, outil relance pendant l'attente : il dit que c'est fait, et de desarmer" '[ $RC != 0 ] && dit "deja faite" && dit "Desarmez" && dit "meme armee" && ! dit "20 min" && ! dit "[o/N]" && [ "$(redemarrages)" != 1 ]'
cp /pc/sortie-suivi /pc/sortie
rm -f /data/openqiara_alarm.json; dormir 15
bon "etat illisible pendant l'attente : pas pris pour un desarmement" '[ "$(redemarrages)" != 1 ]'
alarme disarmed; attendre '[ "$(redemarrages)" = 1 ]' 60
bon "alarme desarmee : redemarrage" '[ "$(redemarrages)" = 1 ] && [ "$(etat)" = redemarrage ]'
kill $ni 2>/dev/null
echo "--- 24 h passees (ici 2 min)"
deposer tient; alarme armed_night; export OQC_ALARME_MAX=120; fond; wait $ip; unset OQC_ALARME_MAX
bon "attente bornee : redemarrage quand meme a la fin, ecrit au journal" '[ "$(redemarrages)" = 1 ] && journal "toujours armee"'
echo "--- --alarme-armee : l'accord donne a l'outil vaut pour le redemarrage"
deposer tient; echo "ALARME_ARMEE=oui" >> /media/oqc/installation.conf; fond; wait $ip
bon "pas d'attente" '[ "$(redemarrages)" = 1 ] && ! journal attente-desarmement'
OQC_SUIVI_MAX=1 niveau 'o\n' --alarme-armee; bon "l'outil transmet cet accord a l'installeur" 'grep -q "^ALARME_ARMEE=oui" /media/oqc/installation.conf'
for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done; rm -rf /tmp/oqc-installer.lock
echo "--- alarme geree par Home Assistant (mode alarmo) : l'etat est demande a la page de la camera"
printf '%s' '{"mqtt":{},"alarm":{"mode":"alarmo"},"video":{"codec":"h265"}}' > /data/openqiara.json
deposer tient; fausse wget 'echo "{\"state\":\"armed_away\"}"'; export OQC_ALARME_MAX=60; fond; wait $ip; unset OQC_ALARME_MAX
bon "page : armee, l'installeur attend" 'journal attente-desarmement && journal "toujours armee"'
vraie wget; deposer tient; fausse wget 'exit 1'; fond; wait $ip; vraie wget
bon "page muette ou protegee : etat inconnu, redemarrage comme avant" '[ "$(redemarrages)" = 1 ] && ! journal attente-desarmement'
echo FIN
