# E2-15 : la mise a niveau SSH arrete la passerelle de l'alarme une a deux minutes et redemarre la camera. Elle regarde
# donc l'etat de l'alarme avant d'ecrire quoi que ce soit : armee, elle s'arrete et l'explique, sauf --alarme-armee.
. /banc/commun.sh
camera_base; demarrer; pc tient
alarme() { printf '{\n  "state": "%s",\n  "mode": "armed_away",\n  "previous_state": "armed_night"\n}' "$1" > /data/openqiara_alarm.json; }
rien_ecrit() { [ ! -e /media/oqc/openqiarad-claude-v20 ] && [ ! -e /media/oqc/A-INSTALLER ] && [ ! -e /data/boot.sh.precedent ] && [ -z "$(ls /pc/paquet | grep sauvegarde-camera)" ]; }
alarme disarmed; niveau '' --essai
bon "alarme desarmee : dit, essai reussi (le champ previous_state ne trompe pas)" '[ $RC = 0 ] && dit "alarme desarmee" && dit "controles reussis"'
for e in armed_away armed_night arming pending triggered; do
  alarme $e; niveau '' --essai
  bon "alarme « $e » : essai a blanc refuse, explique" '[ $RC != 0 ] && dit "alarme" && dit "$e" && dit "Desarmez" && dit "--alarme-armee" && ! dit "controles reussis"'
done
alarme armed_away; niveau 'o\n'
bon "alarme armee : refus avant toute question, rien d'ecrit" '[ $RC != 0 ] && ! dit "[o/N]" && rien_ecrit'
niveau '' --oui
bon "alarme armee et --oui : refus aussi" '[ $RC != 0 ] && dit "Desarmez" && rien_ecrit'
niveau '' --essai --alarme-armee
bon "option explicite --alarme-armee : l'outil passe, en le disant" '[ $RC = 0 ] && dit "alarme" && dit "armed_away" && dit "controles reussis"'
# etat illisible : fichier absent
rm -f /data/openqiara_alarm.json; niveau '' --essai
bon "etat de l'alarme illisible : dit, sans bloquer" '[ $RC = 0 ] && dit "etat de l'"'"'alarme inconnu"'
niveau 'n\n'
bon "etat inconnu : la question demande de verifier l'alarme" 'dit "DESARMEE" && rien_ecrit'
# alarme geree par Home Assistant (mode alarmo) : le fichier de la camera ne dit rien, l'etat est demande a la page
printf '%s' '{"mqtt":{"broker":"tcp://192.168.1.10:1883"},"alarm":{"mode":"alarmo","alarmo_state_topic":"alarmo/state"},"video":{"codec":"h265"}}' > /data/openqiara.json
alarme armed_away   # reste d'un ancien mode : ne compte pas
page() { printf '#!/bin/sh\n%s\n' "$1" > /banc/bin/curl; chmod 755 /banc/bin/curl; }
page 'echo "{\"state\":\"disarmed\"}"'; niveau '' --essai
bon "mode alarmo, page : desarmee (le vieux fichier de la camera est ignore)" '[ $RC = 0 ] && dit "alarme desarmee"'
page 'echo "{\"state\":\"armed_home\",\"previous_state\":\"disarmed\"}"'; niveau '' --essai
bon "mode alarmo, page : armee, refus" '[ $RC != 0 ] && dit "armed_home" && dit "Desarmez"'
page 'echo "{\"error\":\"unauthorized\"}"; exit 0'; niveau '' --essai
bon "mode alarmo, page protegee par mot de passe : etat inconnu, sans bloquer" '[ $RC = 0 ] && dit "etat de l'"'"'alarme inconnu"'
page 'exit 7'; niveau '' --essai
bon "mode alarmo, page injoignable : etat inconnu, sans bloquer" '[ $RC = 0 ] && dit "etat de l'"'"'alarme inconnu"'
bon "la page est interrogee a l'adresse de la camera, sans rien envoyer d'autre" 'page "echo \"\$*\" > /pc/curl.args"; niveau "" --essai; grep -q "http://192.168.1.50/api/v1/alarm" /pc/curl.args && ! grep -qiE "user|pass|-d |--data" /pc/curl.args'
rm -f /banc/bin/curl
# alarme armee PENDANT la mise a niveau (apres les controles, avant le lancement de l'installation)
printf '%s' '{"mqtt":{"broker":"tcp://192.168.1.10:1883"},"alarm":{"mode":"standalone"},"video":{"codec":"h265"}}' > /data/openqiara.json
alarme disarmed
( i=0; while [ ! -e /media/oqc/boot.sh ] && [ $i -lt 600 ]; do dormir 0.05; i=$((i + 1)); done; alarme armed_away ) &
OQC_SUIVI_MAX=1 niveau 'o\n'
bon "alarme armee entre-temps : l'installation n'est pas lancee, et c'est explique" '[ $RC != 0 ] && dit "entre-temps" && [ ! -e /media/oqc/A-INSTALLER ] && ! dit "installation lancee"'
bon "le message dit ce qui a deja ete fait et comment reprendre" 'dit "relancer" && dit "paquet"'
echo "--- S-08 : alarme desarmee au debut, etat illisible au moment de lancer l'installation"
neuf() { local p; for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done; rm -rf /tmp/oqc-installer.lock /media/oqc; mkdir -p /media/oqc; }
neuf; alarme disarmed
( i=0; while [ ! -e /media/oqc/boot.sh ] && [ $i -lt 600 ]; do dormir 0.05; i=$((i + 1)); done; rm -f /data/openqiara_alarm.json ) &
OQC_SUIVI_MAX=1 niveau 'o\n'; wait $!
bon "S-08, etat devenu illisible : installation non lancee, dit, avec quoi faire" '[ $RC != 0 ] && [ ! -e /media/oqc/A-INSTALLER ] && ! dit "installation lancee" && grep "^ERREUR" /pc/sortie | grep "alarme" | grep -q "relancer"'
neuf; alarme disarmed
( i=0; while [ ! -e /media/oqc/boot.sh ] && [ $i -lt 600 ]; do dormir 0.05; i=$((i + 1)); done; rm -f /data/openqiara_alarm.json ) &
OQC_SUIVI_MAX=1 niveau 'o\n' --alarme-armee; wait $!
bon "S-08, meme cas avec --alarme-armee : l'outil passe" 'dit "installation lancee"'
neuf; rm -f /data/openqiara_alarm.json; OQC_SUIVI_MAX=1 niveau 'o\n'
bon "etat inconnu des le debut, accord donne apres la mise en garde : l'outil passe" 'dit "DESARMEE" && dit "installation lancee"'
neuf; OQC_SUIVI_MAX=1 niveau '' --oui
bon "S-08, etat inconnu et --oui : arret (personne n'a pu verifier l'alarme), rien d'ecrit" '[ $RC != 0 ] && grep "^ERREUR" /pc/sortie | grep -q "sans --oui" && [ -z "$(ls /media/oqc)" ]'
echo "--- PRE-01 : reglage change, pas encore en service"
# Alarmo est en service et arme, puis le reglage passe a « autonome » sans redemarrage (Q-04) : le fichier de la
# camera ne vaut plus rien, seule la page dit la verite.
printf '%s' '{"mqtt":{"broker":"tcp://192.168.1.10:1883"},"alarm":{"mode":"standalone"},"video":{"codec":"h265"}}' > /data/openqiara.json
bon "le banc n'a pas de reseau : aucun appareil de la maison ne peut etre appele" '[ "$(ls /sys/class/net 2>/dev/null | grep -vx lo)" = "" ] && ! grep -qv "^Iface" /proc/net/route'
page 'echo "{\"state\":\"armed_away\",\"restart_required\":true}"'
neuf; alarme disarmed; OQC_SUIVI_MAX=1 niveau 'o\n'
bon "PRE-01, reglage autonome pas encore en service, fichier « disarmed », page armee : refus, rien d'ecrit" '[ $RC != 0 ] && dit "armed_away" && dit "Desarmez" && [ -z "$(ls /media/oqc)" ]'
neuf; rm -f /data/openqiara_alarm.json; OQC_SUIVI_MAX=1 niveau 'o\n'
bon "PRE-01, meme cas, fichier absent : refus, rien d'ecrit" '[ $RC != 0 ] && dit "armed_away" && dit "Desarmez" && [ -z "$(ls /media/oqc)" ]'
neuf; page 'echo "{\"state\":\"disarmed\",\"restart_required\":true}"'; alarme armed_away; niveau '' --essai
bon "PRE-01, fichier arme : cru, meme si la page dit desarmee" '[ $RC != 0 ] && dit "armed_away" && dit "Desarmez"'
page 'exit 7'; alarme disarmed; niveau '' --essai
bon "PRE-01, page muette et fichier « disarmed » : l'outil continue, comme avant" '[ $RC = 0 ] && dit "alarme desarmee" && dit "controles reussis"'
rm -f /banc/bin/curl
neuf; rm -f /data/openqiara_alarm.json
echo FIN
