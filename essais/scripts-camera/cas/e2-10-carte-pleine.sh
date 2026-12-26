# E2-10 : carte SD presque pleine a cause des anciens enregistrements (/media/720p). L'outil ne doit plus refuser
# « 60000 Kio necessaires » sans rien proposer : il propose d'abord le menage, le fait tout de suite si on l'accepte
# (avant de deposer le paquet, qui a besoin de cette place), et dit toujours exactement ce qui a ete fait.
. /banc/commun.sh
camera_base; demarrer; pc tient
pleine() { rm -rf /media/720p /media/oqc /media/remplissage; mkdir -p /media/720p/2025-10-01 /media/oqc
  dd if=/dev/zero of=/media/720p/2025-10-01/a.ts bs=1M count=200 2>/dev/null; dd if=/dev/zero of=/media/remplissage bs=1M count=60 2>/dev/null; }
libres() { df -k /media | awk 'NR==2{print $4}'; }
intacte() { [ -s /media/720p/2025-10-01/a.ts ] && [ ! -e /media/oqc/openqiarad-claude-v20 ] && [ ! -e /media/oqc/A-INSTALLER ] && [ ! -e /data/boot.sh.precedent ]; }
pleine
bon "la carte simulee manque de place ($(libres) Kio libres)" '[ "$(libres)" -lt 60000 ]'
niveau '' --essai
bon "essai a blanc : place insuffisante dite, menage annonce, code d'erreur" '[ $RC != 0 ] && dit "60000 necessaires" && dit "anciens enregistrements" && dit "200 Mio"'
bon "essai a blanc : rien d'efface, rien d'ecrit" 'intacte && ! dit DEFINITIVEMENT'
niveau '' --oui
bon "--oui : refus explique (jamais d'effacement sans accord), rien d'efface" '[ $RC != 0 ] && dit "sans --oui" && intacte'
niveau 'o\nn\n'
bon "menage refuse : mise a niveau refusee, rien d'efface ni d'ecrit" '[ $RC != 0 ] && dit DEFINITIVEMENT && dit "60000 necessaires" && dit "Rien n'"'"'a ete ecrit" && intacte'
niveau 'n\n'
bon "mise a niveau refusee a la premiere question : aucune question d'effacement" '[ $RC != 0 ] && ! dit DEFINITIVEMENT && intacte'
# le service hls tourne encore : le menage ne se fait pas, l'outil s'arrete sans rien ecrire
cp /banc/faux-ancien-tient /pc/hls; /pc/hls & /banc/bin/sleep 2
niveau 'o\no\n'
bon "menage accepte mais service hls en marche : rien efface, refus explique" '[ $RC != 0 ] && dit "hls" && intacte'
pkill -9 hls; /banc/bin/sleep 1
# accord : menage fait tout de suite, puis la mise a niveau continue (suivi coupe apres 1 s : seul le debut nous interesse)
OQC_SUIVI_MAX=1 niveau 'o\no\n'
bon "menage accepte : enregistrements effaces tout de suite, dossier garde" '[ -d /media/720p ] && [ -z "$(ls -A /media/720p)" ] && dit "effaces" && dit "tout de suite" && ! dit "pendant l'"'"'installation"'
bon "puis le paquet est depose et l'installation lancee" '[ -s /media/oqc/openqiarad-claude-v20 ] && dit "installation lancee" && [ -s /data/boot.sh.precedent ]'
bon "le menage n'est pas redemande a la camera" 'grep -q "^MENAGE_720P=non" /media/oqc/installation.conf'
bon "le fichier de remplissage, lui, n'a pas ete touche" '[ -s /media/remplissage ]'
pkill -9 -f installer.sh; rm -rf /tmp/oqc-installer.lock /media/oqc/A-INSTALLER
# carte pleine sans anciens enregistrements : refus, avec la marche a suivre
pleine; rm -rf /media/720p; dd if=/dev/zero of=/media/remplissage2 bs=1M count=200 2>/dev/null
niveau 'o\n'
bon "carte pleine sans anciens enregistrements : refus avant toute question, conseil" '[ $RC != 0 ] && dit "60000 necessaires" && dit "LISEZ-MOI.md, « Carte presque pleine »" && ! dit "[o/N]" && [ ! -e /media/oqc/openqiarad-claude-v20 ]'
echo FIN
