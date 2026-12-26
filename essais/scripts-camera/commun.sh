# commun.sh : fonctions des cas d'essai (executees dans la camera simulee, par bash).
# bon <nom> <condition> ; en echec, la fin de la derniere sortie est montree : elle est ecrasee par le passage suivant
bon() { if eval "$2"; then echo "ok    $1"; else echo "ECHEC $1"; tail -n 5 /pc/sortie 2>/dev/null | cut -c1-300 | sed 's/^/   sortie : /'; fi; }
# defaut <constat> <nom> <condition> : bon comportement attendu, absent de la V19. Tant qu'il manque : « CONNU », sans
# echec. Le jour ou il est la, le controle echoue expres : le lot qui corrige remplace « defaut » par « bon ».
defaut() { if eval "$3"; then echo "ECHEC $2 : $1 semble corrige, remplacer « defaut » par « bon » dans ce cas"; else echo "CONNU $1 : $2"; fi; }
cam() { /banc/bin/shcam -c "$1"; }                                        # commande jouee par le shell de la camera
empreinte() { sha256sum "$1" 2>/dev/null | cut -c1-16; }
ancien_boot() { # le vrai boot.sh publie avec la V18 : un script que l'outil doit reconnaitre et remplacer sans question
  cp /banc/boot-publies/boot-v18.sh "$1"; chmod 755 "$1"
}
perso_boot() { ancien_boot "$1"; echo '# ma ligne personnelle' >> "$1"; }   # le meme, modifie par l'utilisateur
camera_base() { # /data d'une camera sous OpenQiara, sans QIARA Plus ; alarme integree, desarmee
  ancien_boot /data/boot.sh
  cp /banc/faux-ancien-tient /data/openqiarad; chmod 755 /data/openqiarad
  printf '%s' '{"mqtt":{"broker":"tcp://192.168.1.10:1883"},"alarm":{"mode":"standalone"},"video":{"codec":"h265","bitrate":2500000,"gop_denum":1}}' > /data/openqiara.json
  printf '{\n  "state": "disarmed"\n}' > /data/openqiara_alarm.json
  echo '# post_boot.sh du banc' > /data/post_boot.sh
  mkdir -p /media/oqc
}
demarrer() { # la boucle de boot.sh : relance /data/openqiarad 10 s (ici 2 s) apres son arret
  printf '#!/bin/bash\nwhile :; do [ -x /data/openqiarad ] && /data/openqiarad -web :80; sleep 10; done\n' > /pc/boucle-de-boot.sh
  ( cd / && exec bash /pc/boucle-de-boot.sh ) > /dev/null 2>&1 &
  /banc/bin/sleep 3
}
pc() { # dossier de l'ordinateur : le paquet $1 (tient|meurt), une cle SSH factice, la configuration
  cp -r "/banc/paquets/$1" /pc/paquet; cd /pc/paquet
  echo "ssh-ed25519 AAAA essai" > /pc/cle.pub; echo "cle privee factice" > /pc/cle
  printf 'CLE_SSH_PUBLIQUE=/pc/cle.pub\nCAMERA_ADRESSE=192.168.1.50\nQIARA_PLUS=non\nSERVICES_CLOUD=laisser\n' > configuration.txt
}
# niveau <reponses> [options] : lance mettre-a-niveau.sh ; sortie dans /pc/sortie, code dans RC
# d'abord, attendre (30 s au plus) que la boucle de demarrage ait relance le programme : un installeur du passage precedent,
# tue par le cas, a pu l'arreter juste avant, et l'outil refuserait alors a juste titre (« OpenQiara ne tourne pas », R5-07)
attendre_programme() { local i=0; until en_marche; do [ $i -lt 60 ] || { echo "BANC : openqiarad ne tourne toujours pas apres 30 s"; return; }; dormir 0.5; i=$((i + 1)); done; }
niveau() { local rep=$1; shift; attendre_programme; printf "$rep" | bash ./mettre-a-niveau.sh "$@" > /pc/sortie 2>&1; RC=$?; }
dit() { grep -qF -- "$1" /pc/sortie; }
# deposer <tient|meurt> [menage] : /media/oqc tel que le laisse l'etape 3 de la mise a niveau (paquet, empreintes, choix)
deposer() {
  local p=/banc/paquets/$1/camera f
  mkdir -p /media/oqc/sauvegarde
  for f in openqiarad-claude-v20 openqiarad-claude-v20-compact qp-setup.sh installer.sh services-cloud.sh reglage.sh boot.sh; do cp "$p/$f" /media/oqc/; done
  for f in openqiarad-claude-v20 openqiarad-claude-v20-compact; do printf '%s  %s\n' "$(sha256sum < "$p/$f" | cut -d' ' -f1)" "$f" > "/media/oqc/$f.sha256"; done
  printf '%s\n' "QIARA_PLUS=non" "SERVICES_CLOUD=laisser" "SSH_SECOURS_PORT=0" "MENAGE_720P=${2:-non}" > /media/oqc/installation.conf
  : > /media/oqc/A-INSTALLER; rm -f /media/oqc/A-VERIFIER /media/oqc/rapport.txt /media/oqc/etat
}
installeur() { cam "sh /media/oqc/installer.sh ${1:-auto}" > /pc/sortie 2>&1; RC=$?; }   # comme le lance post_boot.sh
etat() { cat /media/oqc/etat 2>/dev/null; }
en_marche() { local p; for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = openqiarad ] && [ -n "$(tr '\0' ' ' < "$p/cmdline" 2>/dev/null)" ] && return 0; done; return 1; }
version_en_marche() { tail -n 1 /tmp/banc/openqiarad.lances 2>/dev/null | sed 's/.*version=//'; }
# fausse <commande> <corps> : remplace une commande de la camera par un faux (script sh) ; vraie <commande> : le retire.
# Le faux est pose dans le PATH (dash, bash) et donne comme fonction a BusyBox ash, qui ne consulte pas le PATH.
fausse() { printf '#!/bin/sh\n%s\n' "$2" > "/banc/bin/$1"; chmod 755 "/banc/bin/$1"; echo "$1() { /banc/bin/$1 \"\$@\"; }" >> /banc/prelude-cas.sh; }
vraie() { rm -f "/banc/bin/$1"; [ -f /banc/prelude-cas.sh ] && sed -i "/^$1() /d" /banc/prelude-cas.sh; return 0; }
SOMMEIL=$(PATH=/usr/bin:/bin command -v sleep); dormir() { "$SOMMEIL" "$@"; }   # sommeil en temps reel (« sleep » est accelere)
