# R5-06 : Ctrl-C ou fenetre fermee pendant la mise a niveau par SSH. L'outil dit a quelle etape il s'est arrete, ce qui a
# ete fait sur la camera, et quoi faire ; il ne dit jamais plus que ce qu'il sait. Joue dans un vrai terminal (pty).
. /banc/commun.sh
arreter_installeur() { for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done; rm -rf /tmp/oqc-installer.lock; }
pc tient; camera_base; demarrer; AV=$(empreinte /data/boot.sh)
cp /banc/bin/ssh /banc/ssh.vrai
# lent <motif> : la commande SSH qui contient ce motif pose /pc/ici, puis dure ; les autres passent
lent() { printf '#!/bin/bash\ncase "${!#}" in *"%s"*) : > /pc/ici; sleep 60;; esac\nexec /banc/ssh.vrai "$@"\n' "$1" > /banc/bin/ssh; chmod 755 /banc/bin/ssh; }
interrompre() { # interrompre <facon> <quand> [options]
  local f=$1 q=$2; shift 2; arreter_installeur; rm -rf /pc/ici /media/oqc sauvegarde-camera-*; rm -f /data/boot.sh.*; mkdir -p /media/oqc; ancien_boot /data/boot.sh
  attendre_programme
  python3 -I /banc/interrompre.py "$f" "$q" /pc/sortie bash ./mettre-a-niveau.sh "$@"; RC=$?; echo >> /pc/sortie; grep ERREUR /pc/sortie | sed 's/^/  /'; }
lancee() { [ -e /media/oqc/A-INSTALLER ]; }

lent 'installer.sh.part'; interrompre ctrlc /pc/ici --oui
bon "Ctrl-C pendant l'envoi : l'etape, l'etat de la camera et la suite sont dits (code $RC)" '[ $RC = 130 ] && grep ERREUR /pc/sortie | grep "envoi du paquet" | grep "version actuelle" | grep -qi "relancer" && ! lancee'
interrompre term /pc/ici --oui
bon "arret demande par le systeme : idem (code $RC)" '[ $RC = 143 ] && grep ERREUR /pc/sortie | grep -q "envoi du paquet" && ! lancee'
interrompre fenetre /pc/ici --oui
bon "fenetre fermee pendant l'envoi : arret, boot.sh intact, rien de lance (code $RC)" '[ $RC = 129 ] && [ "$(empreinte /data/boot.sh)" = "$AV" ] && ! lancee'
cp /banc/ssh.vrai /banc/bin/ssh; interrompre ctrlc 'dit:[o/N]'
bon "Ctrl-C a la question : arret, « rien n'a ete ecrit », ce qui est vrai (code $RC)" '[ $RC = 130 ] && dit "rien n'"'"'a ete ecrit" && [ -z "$(ls /media/oqc)" ]'
lent ': > /media/oqc/A-INSTALLER'; interrompre ctrlc /pc/ici --oui
bon "Ctrl-C pendant l'ordre de lancement : il ne pretend pas savoir si l'installation est partie" '[ $RC = 130 ] && grep ERREUR /pc/sortie | grep -q "peut-etre partie" && ! dit "pas lancee"'
cp /banc/ssh.vrai /banc/bin/ssh; interrompre ctrlc 'dit:suivi (' --oui
bon "Ctrl-C pendant le suivi : il dit que l'installation continue seule, et comment la suivre" '[ $RC = 130 ] && lancee && grep ERREUR /pc/sortie | grep "continue seule" | grep -q "installer.sh etat"'
arreter_installeur
echo FIN
