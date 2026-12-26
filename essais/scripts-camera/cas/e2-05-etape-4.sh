# E2-05 : etape 4 de la mise a niveau SSH (boot.sh et post_boot.sh remplaces sur la camera). Elle ne doit jamais dire
# « remplace » quand rien ne l'a ete, jamais laisser une copie vide passer pour une sauvegarde, jamais ecraser un script
# sans en garder la copie, et toujours laisser un boot.sh entier, carte pleine ou arret brutal compris.
. /banc/commun.sh
. /banc/paquets/tient/commun.sh
NEUF=/banc/paquets/tient/camera/boot.sh
bloc_post_boot > /pc/bloc.txt
sha() { sha256sum "$1" | cut -d" " -f1; }
etape4() { cam "$(script_etape4 "${1:-connu}" "${2-$(sha /data/boot.sh)}")" > /pc/sortie 2>&1; RC=$?; }
neuve() { rm -rf /data/* /media/oqc; camera_base; cp "$NEUF" /media/oqc/boot.sh; cp /pc/bloc.txt /media/oqc/post_boot-bloc.txt; AV=$(empreinte /data/boot.sh); PB=$(empreinte /data/post_boot.sh); }
restes() { ls /data | grep -c 'tmp$'; }
remplir() { dd if=/dev/zero of=/data/remplissage bs=1k count="$1" 2>/dev/null; }   # remplir <Kio> ; « tout » : jusqu au bout
tout() { dd if=/dev/zero of=/data/remplissage bs=4k 2>/dev/null; }
libres() { df -k /data | awk 'NR==2{print $4}'; }

neuve; etape4
bon "cas normal : boot.sh remplace, executable, dit" '[ $RC = 0 ] && cmp -s "$NEUF" /data/boot.sh && [ -x /data/boot.sh ] && dit "boot.sh remplace"'
bon "copies de l'ancien : .avant-v16 et .precedent" '[ "$(empreinte /data/boot.sh.avant-v16)" = "$AV" ] && [ "$(empreinte /data/boot.sh.precedent)" = "$AV" ]'
bon "bloc en tete de post_boot.sh, copie gardee, aucun reste" 'head -n 1 /data/post_boot.sh | grep -q ">>> openqiara-claude" && [ "$(empreinte /data/post_boot.sh.avant-v16)" = "$PB" ] && bash -n /data/post_boot.sh && [ "$(restes)" = 0 ]'
S=$(cat /data/boot.sh /data/post_boot.sh | sha256sum); etape4
bon "second passage : rien ne change, rien n'est annonce" '[ $RC = 0 ] && [ "$S" = "$(cat /data/boot.sh /data/post_boot.sh | sha256sum)" ] && ! dit remplace && [ "$(empreinte /data/boot.sh.avant-v16)" = "$AV" ]'

neuve; echo "# ma ligne a moi" >> /data/boot.sh; MIEN=$(empreinte /data/boot.sh); echo "copie d une tres ancienne installation" > /data/boot.sh.avant-v16; etape4 personnel
bon "script personnel, remplacement accepte : remplace, copie a son nom (.personnel-<empreinte>) et .precedent" '[ $RC = 0 ] && cmp -s "$NEUF" /data/boot.sh && [ "$(empreinte /data/boot.sh.precedent)" = "$MIEN" ] && [ "$(empreinte /data/boot.sh.personnel-$(echo "$MIEN" | cut -c1-12))" = "$MIEN" ] && dit "/data/boot.sh.personnel-"'
bon "l'ancienne copie .avant-v16 n'est pas ecrasee" 'grep -q "tres ancienne" /data/boot.sh.avant-v16'
neuve; echo "# ma ligne a moi" >> /data/boot.sh; MIEN=$(empreinte /data/boot.sh); etape4 garder
bon "script personnel garde (S-05) : pas un octet change, dit, le bloc de post_boot.sh est place" '[ $RC = 0 ] && [ "$(empreinte /data/boot.sh)" = "$MIEN" ] && ! dit "boot.sh remplace" && dit "garde tel quel" && [ ! -e /data/boot.sh.precedent ] && head -n 1 /data/post_boot.sh | grep -q ">>> openqiara-claude"'
neuve; echo "# ma ligne a moi" >> /data/boot.sh; MIEN=$(empreinte /data/boot.sh); cam "$(script_etape4)" > /pc/sortie 2>&1
bon "sans choix explicite, l'etape 4 ne remplace rien" '[ "$(empreinte /data/boot.sh)" = "$MIEN" ]'
neuve; echo "# ma ligne a moi" >> /data/boot.sh; MIEN=$(empreinte /data/boot.sh); C=/data/boot.sh.personnel-$(echo "$MIEN" | cut -c1-12); echo tronque > "$C"; tout; etape4 personnel
bon "script personnel, carte pleine : pas de remplacement sans copie entiere" '[ $RC != 0 ] && dit ECHEC && [ "$(empreinte /data/boot.sh)" = "$MIEN" ] && [ "$(restes)" = 0 ]'

neuve; etape4 connu ''; r=$RC; etape4 connu "$(sha "$NEUF")"
bon "R5-04, empreinte de depart absente ou differente : pas remplace, dit, aucune copie ecrite" '[ $r != 0 ] && [ $RC != 0 ] && dit "a change" && [ "$(empreinte /data/boot.sh)" = "$AV" ] && [ ! -e /data/boot.sh.precedent ]'

neuve; : > /data/boot.sh.avant-v16; etape4
bon "copie .avant-v16 vide (reste d'une carte pleine) : refaite" '[ $RC = 0 ] && [ "$(empreinte /data/boot.sh.avant-v16)" = "$AV" ]'

neuve; tout; etape4
bon "carte pleine : echec dit, code d'erreur" '[ $RC != 0 ] && dit ECHEC && ! dit "boot.sh remplace"'
bon "carte pleine : boot.sh et post_boot.sh intacts" '[ "$(empreinte /data/boot.sh)" = "$AV" ] && [ "$(empreinte /data/post_boot.sh)" = "$PB" ]'
bon "carte pleine : ni copie vide ni reste" '[ ! -e /data/boot.sh.avant-v16 ] && [ ! -e /data/boot.sh.precedent ] && [ "$(restes)" = 0 ]'

neuve; cp /data/boot.sh /data/boot.sh.avant-v16; tout; etape4
bon "carte pleine, copie deja la : pas de faux « remplace », boot.sh intact, aucun reste" '[ $RC != 0 ] && dit ECHEC && ! dit "boot.sh remplace" && [ "$(empreinte /data/boot.sh)" = "$AV" ] && [ "$(restes)" = 0 ]'

# place pour les copies de l'ancien, pas pour le nouveau script
neuve; cp /data/boot.sh /data/boot.sh.avant-v16; remplir $(( $(libres) - 28 )); etape4
bon "carte presque pleine ($(libres) Kio) : jamais de boot.sh tronque" '[ -x /data/boot.sh ] && { [ "$(empreinte /data/boot.sh)" = "$AV" ] || cmp -s "$NEUF" /data/boot.sh; } && [ "$(restes)" = 0 ]'
bon "carte presque pleine : le message dit ce qui s'est passe" 'if cmp -s "$NEUF" /data/boot.sh; then dit "boot.sh remplace"; else [ $RC != 0 ] && dit ECHEC && ! dit "boot.sh remplace"; fi'

# boot.sh deja a jour, carte pleine pour post_boot.sh seulement
neuve; cp "$NEUF" /data/boot.sh; i=0; while [ $i -lt 400 ]; do echo "echo reglage local numero $i"; i=$((i + 1)); done >> /data/post_boot.sh; PB=$(empreinte /data/post_boot.sh); remplir $(( $(libres) - 12 )); etape4
bon "post_boot.sh, carte presque pleine : jamais tronque ni remplace a moitie" '[ "$(empreinte /data/post_boot.sh)" = "$PB" ] || { head -n 1 /data/post_boot.sh | grep -q ">>> openqiara-claude" && [ "$(grep -c "reglage local numero" /data/post_boot.sh)" = 400 ]; }'
bon "post_boot.sh, carte presque pleine : echec dit ou bloc entier, aucun reste" '{ [ $RC != 0 ] && dit ECHEC && ! dit "bloc place"; } || dit "bloc place"; [ "$(restes)" = 0 ]'

neuve; printf '#!/bin/sh\niptables -A INPUT -j ACCEPT\nexit 0\n' > /data/post_boot.sh; etape4
bon "post_boot.sh avec #! et exit : bloc en deuxieme ligne, avant le exit" '[ $RC = 0 ] && [ "$(sed -n 1p /data/post_boot.sh)" = "#!/bin/sh" ] && sed -n 2p /data/post_boot.sh | grep -q ">>> openqiara-claude" && tail -n 1 /data/post_boot.sh | grep -q "^exit 0"'
neuve; printf 'if true; then\n' > /data/post_boot.sh; PB=$(empreinte /data/post_boot.sh); etape4
bon "post_boot.sh casse : refuse, laisse tel quel" '[ $RC != 0 ] && dit ECHEC && [ "$(empreinte /data/post_boot.sh)" = "$PB" ] && [ "$(restes)" = 0 ]'
neuve; printf '#!/bin/bash\nif true; then\n' > /media/oqc/boot.sh; etape4
bon "nouveau boot.sh refuse par le shell de la camera : l'ancien reste" '[ $RC != 0 ] && dit ECHEC && [ "$(empreinte /data/boot.sh)" = "$AV" ] && [ "$(restes)" = 0 ]'

# 150 arrets brutaux au hasard pendant l'etape : boot.sh est toujours l'ancien ou le nouveau, entier et executable
neuve; anc=0; nouv=0; autre=0; N=$(empreinte "$NEUF"); SC=$(script_etape4 connu "$(sha /data/boot.sh)")
for i in $(seq 1 150); do
  ancien_boot /data/boot.sh; rm -f /data/boot.sh.avant-v16 /data/boot.sh.precedent /data/*.tmp
  /banc/bin/shcam -c "$SC" > /dev/null 2>&1 & p=$!
  dormir 0.0$(( RANDOM % 3 ))$(( RANDOM % 10 )); pkill -9 -P $p 2>/dev/null; kill -9 $p 2>/dev/null; wait $p 2>/dev/null
  e=$(empreinte /data/boot.sh)
  if [ ! -x /data/boot.sh ]; then autre=$((autre + 1)); elif [ "$e" = "$AV" ]; then anc=$((anc + 1)); elif [ "$e" = "$N" ]; then nouv=$((nouv + 1)); else autre=$((autre + 1)); fi
  for c in /data/boot.sh.avant-v16 /data/boot.sh.precedent; do [ -e "$c" ] && [ "$(empreinte "$c")" != "$AV" ] && autre=$((autre + 1)); done
done
echo "150 arrets brutaux : ancien entier $anc, nouveau entier $nouv, autre $autre"
bon "150 arrets brutaux : jamais de boot.sh ni de copie abime" '[ $autre = 0 ] && [ $((anc + nouv)) = 150 ]'
etape4
bon "apres un arret brutal : le passage suivant termine le travail, sans reste" '[ $RC = 0 ] && cmp -s "$NEUF" /data/boot.sh && [ "$(restes)" = 0 ]'
echo FIN
