# PRE-01 (suite de S-16) : l'alarme etait geree par Alarmo, armee, puis le reglage est passe a « autonome » sans
# redemarrage (Q-04). Alarmo est encore en service : le fichier de la camera ne vaut rien, seule la page dit la verite.
# L'installeur l'ecoute aussi, et attend le desarmement. Cas a part de s-16 pour etre joue de front (60 s par installation).
. /banc/commun.sh
alarme() { printf '{\n  "state": "%s",\n  "previous_state": "disarmed"\n}' "$1" > /data/openqiara_alarm.json; }
page() { printf '{"state":"%s","restart_required":true}\n' "$1" > /pc/page; }
redemarrages() { grep -c reboot /tmp/banc/appels 2>/dev/null; }
fond() { rm -f /tmp/banc/appels /media/oqc/installation.log; cam "sh /media/oqc/installer.sh auto" > /pc/sortie 2>&1 & ip=$!; }
# attendre <condition> <demi-secondes> : s'arrete aussi quand l'installeur est fini
attendre() { local i=0; while ! eval "$1" && kill -0 $ip 2>/dev/null && [ $i -lt "$2" ]; do dormir 0.5; i=$((i + 1)); done; }
journal() { grep -q -- "$1" /media/oqc/installation.log; }
camera_base; demarrer; mkdir -p /pc; fausse wget 'cat /pc/page'
echo "--- fichier « disarmed », page armee, puis desarmee"
page armed_away; deposer tient; alarme disarmed; fond; attendre '[ "$(etat)" = attente-desarmement ]' 400; dormir 15
bon "PRE-01, fichier « disarmed », page armee : l'installeur attend" '[ "$(etat)" = attente-desarmement ] && [ "$(redemarrages)" != 1 ]'
page disarmed; attendre '[ "$(redemarrages)" = 1 ]' 60; wait $ip
bon "PRE-01, puis page desarmee : redemarrage" 'journal "alarme desarmee : redemarrage" && [ "$(redemarrages)" = 1 ]'
echo "--- fichier absent, page armee"
page armed_away; deposer tient; rm -f /data/openqiara_alarm.json; export OQC_ALARME_MAX=60; fond; wait $ip; unset OQC_ALARME_MAX
bon "PRE-01, fichier absent, page armee : l'installeur attend" 'journal attente-desarmement && journal "toujours armee"'
echo "--- page muette"
vraie wget; fausse wget 'exit 1'; deposer tient; alarme disarmed; fond; wait $ip; vraie wget
bon "PRE-01, page muette et fichier « disarmed » : redemarrage sans attente, comme avant" '[ "$(redemarrages)" = 1 ] && ! journal attente-desarmement'
echo FIN
