# S-20 : une installation reussie retire de /media/oqc les programmes des versions precedentes (19 Mio chacune), V19
# comprise, et rien d'autre : ni ceux de ce paquet, ni la copie de securite, ni un fichier de l'utilisateur. Une
# installation en echec ne retire rien.
. /banc/commun.sh
O=/media/oqc
restes() { ( cd $O && ls | grep -E '^openqiarad-claude-v[0-9]' | grep -v '^openqiarad-claude-v20' | tr '\n' ' ' ); }
anciens() { local v; for v in 15 18 19; do for f in openqiarad-claude-v$v openqiarad-claude-v$v-compact; do echo "programme $f" > $O/$f; echo "empreinte $f" > $O/$f.sha256; done; done
  echo perso > $O/openqiarad-perso; echo note > $O/note-v19.txt; echo garde > $O/sauvegarde/openqiarad-claude-v19; }
ceux_du_paquet() { ( cd $O && for f in openqiarad-claude-v20 openqiarad-claude-v20-compact; do [ -s $f ] && [ -s $f.sha256 ] && [ "$(sha256sum < $f | cut -d' ' -f1)" = "$(cut -d' ' -f1 $f.sha256)" ] || exit 1; done ); }

camera_base; demarrer; deposer tient; anciens
echo abime >> $O/openqiarad-claude-v20-compact; installeur
bon "installation en echec (paquet abime) : rien n'est retire" 'etat | grep -q "^echec : empreinte" && [ "$(restes | wc -w)" = 12 ]'
deposer tient; installeur
bon "installation reussie : aller au bout" '[ "$(etat)" = redemarrage ]'
echo "restes : $(restes)"
bon "programmes des V15 a V18 retires" '! restes | grep -qE "v1[5-8]"'
bon "programmes de la V19 retires, empreintes comprises" '! restes | grep -q v19'
bon "ceux de ce paquet sont la, entiers" ceux_du_paquet
bon "rien d'autre n'est retire" '[ "$(cat $O/openqiarad-perso)" = perso ] && [ "$(cat $O/note-v19.txt)" = note ] && [ "$(cat $O/sauvegarde/openqiarad-claude-v19)" = garde ] && [ -s $O/sauvegarde/openqiarad-avant-v16 ]'
OQC_WAIT_MAX=5 installeur
bon "apres le menage, le rapport reconnait la version en service" 'grep -q "^OK   version en service : OpenQIARA Claude V20" $O/rapport.txt'
echo FIN
