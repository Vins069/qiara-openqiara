# E2-04 : camera SANS QIARA Plus (personne d'autre ne revient en arriere). Si la V20 posee par l'installeur ne tient pas
# en marche, le binaire d'origine doit etre remis : la passerelle radio de l'alarme ne reste jamais arretee. Y compris
# quand la camera a redemarre entre-temps (chien de garde du microcontroleur, 5 a 6 min sans OpenQiara ; coupure).
. /banc/commun.sh
camera_base; demarrer; deposer meurt
ORIG=$(sha256sum < /data/openqiarad)
installeur
bon "V20 qui ne tient pas : echec dit, avec le retour au binaire d'origine" 'etat | grep -q "^echec" && etat | grep -q "binaire d.origine a ete remis"'
bon "le binaire d'origine est de nouveau /data/openqiarad" '[ "$(sha256sum < /data/openqiarad)" = "$ORIG" ]'
/banc/bin/sleep 15
bon "OpenQiara (version d'origine) est de nouveau en marche" 'en_marche && [ "$(version_en_marche)" = ancien ]'
bon "l'installation ne sera pas rejouee a chaque demarrage, aucun redemarrage ordonne" '[ ! -e /media/oqc/A-INSTALLER ] && [ ! -e /media/oqc/A-VERIFIER ] && ! grep -q reboot /tmp/banc/appels 2>/dev/null'
bon "aucun reste (fichier temporaire, temoin de remplacement)" '[ -z "$(ls /data | grep tmp$)" ] && [ ! -e /media/oqc/sauvegarde/remplacement-en-cours ]'
installeur
bon "installeur relance ensuite : ne fait plus rien" '[ "$(sha256sum < /data/openqiarad)" = "$ORIG" ] && etat | grep -q "binaire d.origine a ete remis"'

# la camera redemarre pendant l'attente (le banc tue l'installeur juste apres le remplacement du binaire)
deposer meurt
cam "sh /media/oqc/installer.sh auto" > /pc/sortie 2>&1 & ip=$!
i=0; while [ "$(sha256sum < /data/openqiarad 2>/dev/null)" = "$ORIG" ] && [ $i -lt 600 ]; do dormir 0.5; i=$((i + 1)); done
dormir 1; pkill -9 -f installer.sh; kill -9 $ip 2>/dev/null; wait $ip 2>/dev/null; rm -rf /tmp/oqc-installer.lock
bon "arret brutal de l'installeur : la V20 qui ne tient pas est en place" '[ "$(sha256sum < /data/openqiarad)" != "$ORIG" ] && [ -e /media/oqc/A-INSTALLER ]'
t0=$(date +%s); installeur; t1=$(date +%s)
bon "au demarrage suivant : binaire d'origine remis, dit" '[ "$(sha256sum < /data/openqiarad)" = "$ORIG" ] && etat | grep -q "binaire d.origine a ete remis"'
bon "en moins de 2 min de camera (ici $((t1 - t0)) s, temps divise par 5)" '[ $((t1 - t0)) -lt 24 ]'
/banc/bin/sleep 15
bon "OpenQiara d'origine en marche, installation close" 'en_marche && [ "$(version_en_marche)" = ancien ] && [ ! -e /media/oqc/A-INSTALLER ]'
echo FIN
