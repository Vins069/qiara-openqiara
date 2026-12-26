# S-05 : un script de demarrage personnel est garde par defaut. Il n'est remplace que sur un « o » a une question a part,
# posee apres un message qui dit ce qui va etre remplace et ou la copie est gardee. Jamais avec --oui.
. /banc/commun.sh
. /banc/paquets/tient/commun.sh
arreter_installeur() { local p; for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done; rm -rf /tmp/oqc-installer.lock; }
Q="Remplacer votre script de demarrage"
pc tient; camera_base; demarrer; NEUF=$PWD/camera/boot.sh
rejouer() { arreter_installeur; rm -rf /media/oqc sauvegarde-camera-*; rm -f /data/boot.sh.*; mkdir -p /media/oqc; }
perso() { rejouer; perso_boot /data/boot.sh; ancien_boot /data/boot.sh.avant-v16; MIEN=$(empreinte /data/boot.sh); }   # .avant-v16 : reste d'un passage plus ancien
garde() { [ "$(empreinte /data/boot.sh)" = "$MIEN" ] && [ -x /data/boot.sh ]; }
lance() { dit "installation lancee"; }
avant_question() { sed '/\[o\/N\]/,$d' /pc/sortie | grep -qF -- "$1"; }   # dit avant la toute premiere question

echo "--- liste des scripts publies"
liste() { printf '%s\n' $BOOT_PUBLIES | cut -d: -f1 | sort; }
go() { grep -oE '"[0-9a-f]{64}": "V[0-9]+"' /banc/depot/bootsh.go | cut -c2-65; }
# la V15 (19a30e10...) est plus ancienne que les mises a jour signees : elle n'est pas dans la liste du programme
bon "le script de ce paquet est dans la liste" 'liste | grep -qx "$(sha256sum < "$NEUF" | cut -d" " -f1)"'
bon "la liste est celle du programme (bootsh.Published), plus la V15 et le script de ce paquet" '[ -n "$(go)" ] && [ "$(liste | grep -v "^19a30e10")" = "$({ go; sha256sum < "$NEUF" | cut -d" " -f1; } | sort -u)" ] && [ "$(liste | grep -c "^19a30e10")" = 1 ]'

echo "--- script personnel"
perso; niveau '' --essai
bon "essai a blanc : le script personnel est annonce, rien n'est ecrit" '[ $RC = 0 ] && dit "personnel" && garde && [ ! -e /media/oqc/boot.sh ]'
perso; OQC_SUIVI_MAX=1 niveau 'n\n'
bon "reponse « n » : script personnel intact" 'garde && [ $RC != 0 ]'
bon "le script personnel est annonce avant tout accord" 'avant_question "/data/boot.sh" && avant_question "personnel"'
perso; OQC_SUIVI_MAX=1 niveau 'o\n'
bon "un seul « o » : la mise a niveau se fait, le script personnel est garde" 'lance && garde && dit "garde tel quel"'
perso; OQC_SUIVI_MAX=1 niveau 'o\nn\n'
bon "« o » puis « n » : idem" 'lance && garde && dit "$Q"'
perso; OQC_SUIVI_MAX=1 niveau 'o\n\n'
bon "« o » puis Entree : idem" 'lance && garde'
perso; OQC_SUIVI_MAX=1 niveau 'o\no\n'; C=/data/boot.sh.personnel-$(echo "$MIEN" | cut -c1-12)
bon "« o » puis « o » : script remplace, copie personnelle entiere sur la camera et sur l'ordinateur" 'lance && cmp -s "$NEUF" /data/boot.sh && [ "$(empreinte "$C")" = "$MIEN" ] && [ "$(empreinte sauvegarde-camera-*/boot.sh)" = "$MIEN" ]'
bon "la question a dit ce qui est remplace et ou est la copie" 'sed "/$Q/q" /pc/sortie | grep -qF "$C" && sed "/$Q/q" /pc/sortie | grep -q "sauvegarde-camera"'
arreter_installeur; rm -f /media/oqc/A-INSTALLER; cp camera/boot.sh /pc/boot.v; echo '# version suivante' >> camera/boot.sh; ( cd camera && rm -f SHA256SUMS && sha256sum * > /pc/s && mv /pc/s SHA256SUMS )
OQC_SUIVI_MAX=1 niveau 'o\n'
bon "passage suivant : script de la distribution remplace sans question, la copie personnelle existe toujours" 'lance && ! dit "$Q" && cmp -s camera/boot.sh /data/boot.sh && [ "$(empreinte "$C")" = "$MIEN" ]'
cp /pc/boot.v camera/boot.sh; ( cd camera && rm -f SHA256SUMS && sha256sum * > /pc/s && mv /pc/s SHA256SUMS )
perso; OQC_SUIVI_MAX=1 niveau '' --oui
bon "avec --oui : script personnel garde, sans question, et c'est dit" 'lance && garde && ! dit "$Q" && dit "garde tel quel"'

echo "--- script publie par la distribution"
rejouer; ancien_boot /data/boot.sh; OQC_SUIVI_MAX=1 niveau 'o\n'
bon "script de la V18 : remplace sans question a part, annonce avant l'accord" 'lance && ! dit "$Q" && cmp -s "$NEUF" /data/boot.sh && avant_question "/data/boot.sh"'

echo "--- script qui change pendant la mise a niveau, entre les controles et l'etape 4 (R5-04)"
changer() { # changer <script> : il prend la place de /data/boot.sh pendant l'envoi du paquet, apres la sauvegarde
  ( i=0; while [ ! -e /media/oqc/qp-setup.sh ] && [ $i -lt 6000 ]; do dormir 0.01; i=$((i + 1)); done
    cp "$1" /data/boot.sh.neuf; chmod 755 /data/boot.sh.neuf; mv /data/boot.sh.neuf /data/boot.sh; [ -e /media/oqc/post_boot-bloc.txt ] || : > /pc/a-temps ) & }
perso_boot /pc/perso-1; { cat /pc/perso-1; echo '# seconde version'; } > /pc/perso-2
rejouer; ancien_boot /data/boot.sh; MIEN=$(empreinte /pc/perso-1); rm -f /pc/a-temps; changer /pc/perso-1; OQC_SUIVI_MAX=1 niveau 'o\n'; wait $!; grep -E 'ECHEC|ERREUR' /pc/sortie | sed 's/^/  /'
bon "R5-04, script publie devenu personnel en route : pas remplace, arret, et c'est dit" '[ -e /pc/a-temps ] && [ $RC != 0 ] && garde && ! lance && grep "^ECHEC" /pc/sortie | grep "a change" | grep -q "Relancer l outil"'
bon "R5-04, aucune copie ecrite ni ecrasee dans ce cas" '[ -z "$(ls /data/boot.sh.* 2>/dev/null)" ]'
rejouer; cp /pc/perso-1 /data/boot.sh; MIEN=$(empreinte /pc/perso-2); rm -f /pc/a-temps; changer /pc/perso-2; OQC_SUIVI_MAX=1 niveau 'o\no\n'; wait $!
bon "R5-04, script personnel modifie apres le « o » : pas remplace non plus" '[ -e /pc/a-temps ] && [ $RC != 0 ] && garde && ! lance'
OQC_SUIVI_MAX=1 niveau 'o\n'
bon "R5-04, relance ensuite : la question est posee pour le nouveau script, et il est garde" 'lance && garde && dit "$Q"'

echo "--- script personnel qui n'appelle pas post_boot.sh : personne ne lancerait la verification finale"
rejouer; printf '#!/bin/bash\n# mon script\n/data/openqiarad -web :80\n' > /data/boot.sh; chmod 755 /data/boot.sh; MIEN=$(empreinte /data/boot.sh); rm -f /tmp/banc/appels
( i=0; while [ "$(etat)" != redemarrage ] && [ $i -lt 1200 ]; do dormir 0.5; i=$((i + 1)); done; dormir 1; : > /tmp/banc/ssh-coupe; dormir 8; rm -f /tmp/banc/ssh-coupe ) &
OQC_SUIVI_MAX=200 niveau 'o\nn\n'; tail -n 25 /pc/sortie
bon "l'outil lance lui-meme la verification apres le redemarrage" 'garde && grep -q reboot /tmp/banc/appels && dit "Rapport d" && dit "version en service : OpenQIARA Claude V20"'
arreter_installeur
echo FIN
