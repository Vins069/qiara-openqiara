# E2-12 et E1-10 : menage des anciens enregistrements (/media/720p) par l'installeur. Le journal ne dit « effaces » que
# si le dossier est vraiment vide ; l'accord d'effacement ne vaut que pour un passage, dans tous les cas ; le rapport
# dit ce qui a ete fait.
. /banc/commun.sh
camera_base; demarrer
remplir720() { mkdir -p /media/720p/2025-10-01 /media/ailleurs; dd if=/dev/zero of=/media/720p/2025-10-01/a.ts bs=1M count=20 2>/dev/null; echo garde > /media/ailleurs/precieux; ln -s /media/ailleurs /media/720p/lien; : > /media/720p/.cache; }
# fonction de l'installeur jouee seule, par le shell de la camera (l'installation complete est jouee dans e2-06)
printf '%s\n' 'OQC=/media/oqc; LOG=$OQC/installation.log; ETAT=$OQC/etat' \
  'log() { echo "$*" >> "$LOG"; }; etat() { echo "$*" > "$ETAT"; }' \
  'free_kb() { df -k "$1" 2>/dev/null | awk "NR==2 {print \$4}"; }' > /pc/menage.sh
sed -n '/^menage_720p() {/,/^}/p' /banc/paquets/tient/camera/installer.sh >> /pc/menage.sh
echo 'menage_720p; echo "code=$?"' >> /pc/menage.sh
menage() { printf '%s\n' "QIARA_PLUS=non" "MENAGE_720P=oui" > /media/oqc/installation.conf; rm -f /media/oqc/installation.log /media/oqc/menage.resultat; cam "sh /pc/menage.sh" > /pc/sortie 2>&1; }
accord() { sed -n 's/^MENAGE_720P=//p' /media/oqc/installation.conf; }
journal() { grep -q -- "$1" /media/oqc/installation.log; }

bon "la fonction menage_720p est bien celle de installer.sh" 'grep -q "^menage_720p() {" /pc/menage.sh && grep -q "mindepth" /pc/menage.sh'
remplir720; menage
bon "menage : dossier vide et garde, fichier cache compris" '[ -d /media/720p ] && [ -z "$(ls -A /media/720p)" ] && journal "effaces a la demande"'
bon "un lien dans le dossier n'entraine rien hors du dossier" '[ "$(cat /media/ailleurs/precieux)" = garde ]'
bon "accord remis a non, resultat note « fait »" '[ "$(accord)" = non ] && [ "$(cat /media/oqc/menage.resultat)" = fait ]'

# E1-10 : le service hls tourne encore : rien n'est efface, et l'accord ne survit pas
remplir720; cp /banc/faux-ancien-tient /pc/hls; /pc/hls & /banc/bin/sleep 2
menage
bon "service hls en marche : rien efface, dit au journal" '[ -s /media/720p/2025-10-01/a.ts ] && journal "hls encore en marche"'
bon "service hls en marche : l'accord d'effacement ne survit pas (E1-10)" '[ "$(accord)" = non ]'
bon "service hls en marche : resultat note, pour le rapport" '[ "$(cat /media/oqc/menage.resultat)" = hls ]'
pkill -9 hls; /banc/bin/sleep 1

# E2-12 : un « find » qui n'efface rien (ici : sans -mindepth) : le journal ne ment pas
fausse find 'for a in "$@"; do [ "$a" = -mindepth ] && { echo "find: unrecognized: -mindepth" >&2; exit 1; }; done; exit 0'
menage
bon "effacement sans effet : le journal dit « incomplet », jamais « effaces »" 'journal "INCOMPLET" && ! journal "effaces a la demande" && [ -s /media/720p/2025-10-01/a.ts ]'
bon "effacement sans effet : accord remis a non, resultat note" '[ "$(accord)" = non ] && [ "$(cat /media/oqc/menage.resultat)" = incomplet ]'
vraie find

rm -rf /media/720p; ln -s /media/ailleurs /media/720p; menage
bon "dossier remplace par un lien : rien efface, accord remis a non" '[ "$(cat /media/ailleurs/precieux)" = garde ] && [ "$(accord)" = non ] && journal "rien a effacer"'
rm -f /media/720p; menage
bon "dossier absent : rien a faire, accord remis a non" '[ "$(accord)" = non ] && journal "rien a effacer"'
echo FIN
