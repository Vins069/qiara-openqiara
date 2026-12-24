# E2-02 : la camera n'a pas la commande « timeout » (releve du 24/12/2026). La taille de /media/720p doit quand meme
# etre mesuree, sinon le menage des anciens enregistrements n'est jamais propose par SSH.
. /banc/commun.sh
camera_base; demarrer; pc tient
mkdir -p /media/720p/2025-10-01; dd if=/dev/zero of=/media/720p/2025-10-01/a.ts bs=1M count=80 2>/dev/null
bon "la camera simulee n'a pas « timeout »" '! cam "timeout 1 true" 2>/dev/null'
niveau '' --essai
bon "essai a blanc reussi" '[ $RC = 0 ] && dit "controles reussis"'
bon "80 Mio d'anciens enregistrements mesures et signales" 'dit "anciens enregistrements" && dit "80 Mio"'
bon "essai a blanc : aucune question, rien d'efface" '! dit DEFINITIVEMENT && [ -s /media/720p/2025-10-01/a.ts ]'
bon "aucun fichier de mesure laisse dans /tmp" '[ -z "$(ls /tmp | grep -v "^banc$")" ]'
# mesure trop longue (ici : un « du » qui ne finit pas) : dit, et propose quand meme, sans bloquer plus de 60 s
fausse du "exec $SOMMEIL 100000"
# sous ash le faux est une fonction : lancee en arriere-plan, elle doit prendre la place du sous-shell (exec), pour que
# l'arret vise bien le faux « du » comme il viserait le vrai
sed -i 's|^du() { /banc/bin/du|du() { exec /banc/bin/du|' /banc/prelude-cas.sh
t0=$(date +%s); niveau '' --essai; t1=$(date +%s); vraie du
bon "mesure qui ne finit pas : abandonnee (60 s au plus, ici 12 s), signalee" '[ $RC = 0 ] && dit "trop longue" && [ $((t1 - t0)) -lt 40 ]'
bon "le « du » abandonne ne tourne plus, rien ne reste dans /tmp" '! cat /proc/[0-9]*/cmdline 2>/dev/null | tr "\0" " " | grep -q "[s]leep 100000" && [ -z "$(ls /tmp | grep -v "^banc$")" ]'
# dossier absent, ou lien : rien a signaler
rm -rf /media/720p; niveau '' --essai
bon "pas de dossier : rien de signale" '[ $RC = 0 ] && ! dit "anciens enregistrements"'
mkdir -p /media/ailleurs; dd if=/dev/zero of=/media/ailleurs/b bs=1M count=80 2>/dev/null; ln -s /media/ailleurs /media/720p; niveau '' --essai
bon "dossier remplace par un lien : rien de signale" '[ $RC = 0 ] && ! dit "anciens enregistrements"'
echo FIN
