# S-03, S-23 : relancer l'outil apres un echec, dire pourquoi on s'arrete.
. /banc/commun.sh
arreter_installeur() { for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done; rm -rf /tmp/oqc-installer.lock; }
essais() { grep -c 'installation de QIARA Plus v10' /media/oqc/installation.log; }
pc tient; camera_base; demarrer
sed -i 's/QIARA_PLUS=non/QIARA_PLUS=oui/' configuration.txt
echo "--- installation qui echoue a l'etape QIARA Plus (elle ne peut pas aboutir dans ce banc)"
deposer tient; sed -i 's/QIARA_PLUS=non/QIARA_PLUS=oui/' /media/oqc/installation.conf
installeur; etat
bon "l'echec est ecrit dans l'etat de l'installation" 'etat | grep -qi "echec\|echoue"'
bon "plus aucun installeur en marche" '[ ! -e /tmp/oqc-installer.lock ]'
bon "S-03, l'etat dit le numero de l'essai et quoi faire" 'etat | grep -q "essai 1 sur 3" && etat | grep -q "relancer"'
OQC_SUIVI_MAX=1 niveau 'o\n'; grep ERREUR /pc/sortie
bon "S-03, apres un echec, l'outil peut etre relance" '! dit "en cours sur la camera" && dit "installation lancee"'
bon "S-03, il dit que l'installation precedente est reprise, et pourquoi elle s'etait arretee" 'dit "ne s'"'"'est pas terminee" && dit "QIARA Plus non installe"'
echo "--- un installeur vraiment en marche"
/banc/bin/sleep 10; bon "l'installeur lance par l'outil tourne" '[ -s /tmp/oqc-installer.lock/pid ]'
OQC_SUIVI_MAX=1 niveau 'o\n'
bon "S-03, installation en cours : refus, avec l'etat et la commande pour la suivre" '[ $RC != 0 ] && dit "en cours sur la camera" && dit "installer.sh etat" && ! dit "[o/N]"'
arreter_installeur; mkdir -p /tmp/oqc-installer.lock; dormir 300 & autre=$!; echo $autre > /tmp/oqc-installer.lock/pid; : > /media/oqc/A-INSTALLER
niveau '' --essai
bon "S-03, verrou laisse par un installeur tue, numero repris par un autre programme : pas « en cours »" '[ $RC = 0 ]'
n1=$(essais); installeur; n2=$(essais)
bon "S-03, meme verrou : l'installeur le reprend" '[ "$n2" -gt "$n1" ]'
kill $autre 2>/dev/null; rm -f /media/oqc/essais-installation
arreter_installeur; [ -e /media/oqc/A-INSTALLER ] || : > /media/oqc/A-INSTALLER
for i in 1 2 3 4; do n1=$(essais); installeur; n2=$(essais); echo "demarrage $i : etape jouee $((n2 - n1)) fois"; done
bon "S-03, l'etape qui echoue n'est plus rejouee au 4e demarrage" '[ "$n1" = "$n2" ]'
bon "S-03, elle l'a ete trois fois, et la fin est dite" '[ ! -e /media/oqc/A-INSTALLER ] && etat | grep -q "^echec : installation arretee apres 3 essais" && etat | grep -q "QIARA Plus non installe"'
OQC_SUIVI_MAX=1 niveau 'o\n'; /banc/bin/sleep 5
bon "S-03, l'outil relance ensuite repart avec trois essais neufs" 'dit "installation lancee" && [ ! -e /media/oqc/essais-installation ]'
echo "--- question sans reponse possible, option sans valeur"
arreter_installeur; rm -f /media/oqc/A-INSTALLER
bash ./mettre-a-niveau.sh < /dev/null > /pc/sortie 2>&1; RC=$?; tail -n 1 /pc/sortie; echo
bon "entree fermee : arret, rien n'est lance" '[ $RC != 0 ] && [ ! -e /media/oqc/A-INSTALLER ]'
bon "S-23, entree fermee : la raison est dite, avec quoi faire" 'grep "^ERREUR" /pc/sortie | grep -q "entree fermee" && dit "terminal"'
bash ./mettre-a-niveau.sh --camera > /pc/sortie 2>&1; RC=$?; tail -n 1 /pc/sortie; echo
bon "--camera sans valeur : refuse" '[ $RC != 0 ]'
bon "S-23, --camera sans valeur : message clair" 'grep -q "^ERREUR.*--camera" /pc/sortie && ! dit "unbound variable"'
bash ./mettre-a-niveau.sh --camera --essai > /pc/sortie 2>&1; RC=$?
bon "S-23, --camera suivi d'une autre option : message clair" '[ $RC != 0 ] && grep -q "^ERREUR.*--camera" /pc/sortie'
bash ./preparer-carte-sd.sh --disque > /pc/sortie 2>&1; RC=$?
bon "S-23, carte SD, --disque sans valeur : message clair" '[ $RC != 0 ] && grep -q "^ERREUR.*--disque" /pc/sortie && ! dit "unbound variable"'
echo "--- S-07 : sauvegarde relue, fichier absent, copie abimee sans que ssh le dise"
arreter_installeur; rm -f /media/oqc/A-INSTALLER; rm -rf sauvegarde-camera-*; rm -f /data/post_boot.sh; OQC_SUIVI_MAX=1 niveau 'o\n'
bon "S-07, post_boot.sh absent de la camera : dit, et aucun fichier vide dans la sauvegarde" 'dit "installation lancee" && dit "post_boot.sh n'"'"'existe pas" && [ -z "$(find sauvegarde-camera-* -size 0)" ] && cmp -s sauvegarde-camera-*/openqiara.json /data/openqiara.json'
arreter_installeur; rm -f /media/oqc/A-INSTALLER; rm -rf sauvegarde-camera-* /media/oqc/*.sh; mv /banc/bin/ssh /banc/ssh.vrai
printf '%s\n' '#!/bin/bash' 'case "${!#}" in "cat /data/boot.sh"*) /banc/ssh.vrai "$@" | head -c 5000; exit 0;; esac' 'exec /banc/ssh.vrai "$@"' > /banc/bin/ssh; chmod 755 /banc/bin/ssh
OQC_SUIVI_MAX=1 niveau 'o\n'; mv /banc/ssh.vrai /banc/bin/ssh
bon "S-07, copie de boot.sh tronquee : arret, dit, rien d'ecrit sur la camera" '[ $RC != 0 ] && ! dit "ok    sauvegarde" && grep ERREUR /pc/sortie | grep -q "boot.sh" && dit "rien n'"'"'a ete ecrit" && [ ! -e /media/oqc/installer.sh ]'
echo FIN
