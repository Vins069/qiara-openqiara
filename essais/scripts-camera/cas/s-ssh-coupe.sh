# S-06, S-07, S-08 : la liaison SSH tombe pendant la mise a niveau. Une mise a niveau complete par point de coupure : a
# chaque appel de ssh, l'un apres l'autre. Aucune coupure ne doit abimer boot.sh, se taire, ni faire passer pour bon ce
# qui ne l'est pas. Deux tours : coupure d'un seul appel (l'outil peut reessayer), puis liaison perdue pour de bon.
. /banc/commun.sh
cp /banc/bin/ssh /banc/ssh.vrai
cat > /banc/bin/ssh <<'EOS'
#!/bin/bash
n=$(( $(cat /pc/nssh 2>/dev/null || echo 0) + 1 )); echo $n > /pc/nssh
c=$(cat /pc/coupe); { [ "$n" = "$c" ] || { [ -e /pc/pour-de-bon ] && [ "$n" -gt "$c" ]; }; } && [ ! -e /pc/retablie ] && { [ -e /pc/commande-coupee ] || printf '%s' "${!#}" > /pc/commande-coupee; echo "client_loop: send disconnect: Broken pipe" >&2; exit 255; }
exec /banc/ssh.vrai "$@"
EOS
chmod 755 /banc/bin/ssh
pc tient; camera_base; demarrer
# installeur qui attend sans rien faire : seul son lancement compte ici, et il ne doit pas remplacer le programme d'un tour a l'autre
sed -i '1a [ "$1" = auto ] \&\& while :; do sleep 5; done' camera/installer.sh; ( cd camera && rm -f SHA256SUMS && sha256sum * > /pc/s && mv /pc/s SHA256SUMS )
tour() { # tour <nom> : une mise a niveau par point de coupure ; pose les listes d'appels en defaut
N=0; coupures=0; abime=; faux_succes=; muettes=; vides=; aveugle=; menteur=; sans_issue=; vu_alarme=non
while [ $N -lt 60 ]; do
  N=$((N + 1))
  for p in /proc/[0-9]*; do tr '\0' ' ' < "$p/cmdline" 2>/dev/null | grep -q 'installer.sh' && kill -9 "${p#/proc/}" 2>/dev/null; done
  rm -rf /media/oqc /tmp/oqc-installer.lock /pc/paquet/sauvegarde-camera-*; mkdir -p /media/oqc
  ancien_boot /data/boot.sh; rm -f /data/boot.sh.* /data/post_boot.sh.*; echo '# post_boot.sh du banc' > /data/post_boot.sh
  ancien=$(empreinte /data/boot.sh); neuf=$(empreinte camera/boot.sh)
  echo $N > /pc/coupe; rm -f /pc/nssh /pc/commande-coupee
  # programme arrete expres avant le tour 31 : le banc doit attendre son retour, et non prendre le refus de l'outil
  # (« OpenQiara ne tourne pas ») pour un parcours fini (R5-07)
  if [ $N = 31 ]; then for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = openqiarad ] && kill -9 "${p#/proc/}"; done; fi
  OQC_SUIVI_MAX=1 niveau 'o\n'
  [ -e /pc/commande-coupee ] || break        # plus rien a couper : toutes les liaisons ont ete essayees
  coupures=$N; lancee=non; [ -e /media/oqc/A-INSTALLER ] && lancee=oui
  b=$(empreinte /data/boot.sh); [ "$b" = "$ancien" ] || [ "$b" = "$neuf" ] || abime="$abime $N"
  [ -x /data/boot.sh ] || abime="$abime $N"
  # le suivi, une fois l'installation lancee, peut perdre la camera : elle redemarre
  if [ $lancee = non ]; then
    [ $RC != 0 ] || faux_succes="$faux_succes $N"
    grep -q '^ERREUR' /pc/sortie || muettes="$muettes $N"
    grep '^ERREUR' /pc/sortie | grep -qi 'relanc\|connexion SSH' || sans_issue="$sans_issue $N"
    # « rien n'a ete ecrit » doit etre vrai
    if grep '^ERREUR' /pc/sortie | grep -qi "rien n'a ete ecrit"; then { [ "$b" = "$ancien" ] && [ -z "$(ls /media/oqc)" ]; } || menteur="$menteur $N"; fi
  fi
  if dit "sauvegarde relue :"; then for f in boot.sh post_boot.sh; do [ -s /pc/paquet/sauvegarde-camera-*/$f ] || vides="$vides $N"; done; fi
  case "$(cat /pc/commande-coupee)" in 'if [ -r /data/openqiara_alarm.json ]'*) vu_alarme=oui
    [ $lancee = non ] || dit "alarme relue" || aveugle="$aveugle $N";; esac
  echo "$1, coupure $N : code=$RC lancee=$lancee ; $(head -c 50 /pc/commande-coupee | tr '\n' ' ') ; $(grep -v '^$' /pc/sortie | grep -E '^ERREUR|lancee' | tail -n 1 | cut -c1-330)"
done
bon "$1 : la mise a niveau entiere a ete coupee a chacune de ses liaisons ($coupures)" '[ $coupures -ge 30 ] && [ $N -lt 60 ]'
bon "$1 : le dernier passage, sans coupure, va jusqu'au lancement de l'installation (R5-07)" '[ ! -e /pc/commande-coupee ] && [ -e /media/oqc/A-INSTALLER ] && dit "installation lancee"'
bon "$1 : boot.sh entier et executable apres chaque coupure${abime:+ (abime :$abime)}" '[ -z "$abime" ]'
bon "$1 : installation non lancee, jamais un code de succes${faux_succes:+ (appels :$faux_succes)}" '[ -z "$faux_succes" ]'
bon "$1 : le second controle de l'alarme a bien ete coupe" '[ $vu_alarme = oui ]'
bon "$1 : S-06, aucune coupure muette${muettes:+ (sans message :$muettes)}" '[ -z "$muettes" ]'
bon "$1 : S-06, chaque message dit de relancer${sans_issue:+ (appels :$sans_issue)}" '[ -z "$sans_issue" ]'
bon "$1 : S-06, « rien n'a ete ecrit » n'est dit que si c'est vrai${menteur:+ (appels :$menteur)}" '[ -z "$menteur" ]'
bon "$1 : S-07, jamais « sauvegarde » annoncee avec un fichier vide (appels :$vides)" '[ -z "$vides" ]'
bon "$1 : S-08, second controle de l'alarme illisible, installation non lancee (appels :$aveugle)" '[ -z "$aveugle" ]'
}
tour "un appel coupe"
: > /pc/pour-de-bon; tour "liaison perdue"; rm -f /pc/pour-de-bon
echo FIN
