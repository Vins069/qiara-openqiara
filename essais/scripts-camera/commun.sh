# commun.sh : fonctions des cas d'essai (executees dans la camera simulee, par bash).
bon() { if eval "$2"; then echo "ok    $1"; else echo "ECHEC $1"; fi; }   # bon <nom> <condition>
cam() { /banc/bin/shcam -c "$1"; }                                        # commande jouee par le shell de la camera
empreinte() { sha256sum "$1" 2>/dev/null | cut -c1-16; }
ancien_boot() { # un boot.sh d'une version precedente, de la taille d'un vrai (19 Kio)
  { printf '#!/bin/bash\n# boot.sh d une version precedente (banc)\n'; i=0; while [ $i -lt 240 ]; do echo "# ligne $i de remplissage, pour la taille d un vrai script de demarrage"; i=$((i + 1)); done; } > "$1"; chmod 755 "$1"
}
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
niveau() { local rep=$1; shift; printf "$rep" | bash ./mettre-a-niveau.sh "$@" > /pc/sortie 2>&1; RC=$?; }
dit() { grep -qF -- "$1" /pc/sortie; }
# deposer <tient|meurt> [menage] : /media/oqc tel que le laisse l'etape 3 de la mise a niveau (paquet, empreintes, choix)
deposer() {
  local p=/banc/paquets/$1/camera f
  mkdir -p /media/oqc/sauvegarde
  for f in openqiarad-claude-v19 openqiarad-claude-v19-compact qp-setup.sh installer.sh services-cloud.sh reglage.sh boot.sh; do cp "$p/$f" /media/oqc/; done
  for f in openqiarad-claude-v19 openqiarad-claude-v19-compact; do printf '%s  %s\n' "$(sha256sum < "$p/$f" | cut -d' ' -f1)" "$f" > "/media/oqc/$f.sha256"; done
  printf '%s\n' "QIARA_PLUS=non" "SERVICES_CLOUD=laisser" "SSH_SECOURS_PORT=0" "MENAGE_720P=${2:-non}" > /media/oqc/installation.conf
  : > /media/oqc/A-INSTALLER; rm -f /media/oqc/A-VERIFIER /media/oqc/rapport.txt /media/oqc/etat
}
installeur() { cam "sh /media/oqc/installer.sh ${1:-auto}" > /pc/sortie 2>&1; RC=$?; }   # comme le lance post_boot.sh
etat() { cat /media/oqc/etat 2>/dev/null; }
en_marche() { local p; for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = openqiarad ] && { tr '\0' ' ' < "$p/cmdline" >/dev/null; return 0; }; done; return 1; }
version_en_marche() { tail -n 1 /tmp/banc/openqiarad.lances 2>/dev/null | sed 's/.*version=//'; }
# fausse <commande> <corps> : remplace une commande de la camera par un faux (script sh) ; vraie <commande> : le retire.
# Le faux est pose dans le PATH (dash, bash) et donne comme fonction a BusyBox ash, qui ne consulte pas le PATH.
fausse() { printf '#!/bin/sh\n%s\n' "$2" > "/banc/bin/$1"; chmod 755 "/banc/bin/$1"; echo "$1() { /banc/bin/$1 \"\$@\"; }" >> /banc/prelude-cas.sh; }
vraie() { rm -f "/banc/bin/$1"; [ -f /banc/prelude-cas.sh ] && sed -i "/^$1() /d" /banc/prelude-cas.sh; return 0; }
SOMMEIL=$(PATH=/usr/bin:/bin command -v sleep); dormir() { "$SOMMEIL" "$@"; }   # sommeil en temps reel (« sleep » est accelere)
