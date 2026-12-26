# S-17 : les scripts du projet d'origine (deploy.sh, install_boot.sh, configure.sh) abiment une camera installee par
# OpenQIARA Claude : lanceur de QIARA Plus ecrase, boot.sh remplace sans copie, configuration reecrite (H.265 perdu).
# Ils refusent donc d'y toucher, et marchent comme avant sur une camera du projet d'origine.
. /banc/commun.sh
export CAM_HOST=192.168.1.50 SSH_KEY=/pc/cle MQTT_BROKER=tcp://192.168.1.10:1883
fausse go 'mkdir -p bin; echo faux > bin/openqiarad'   # pas de compilation ici
etat_data() { cat /data/openqiarad /data/openqiara.json /data/boot.sh | sha256sum; }
lancer() { bash /banc/depot/scripts/$1.sh > /pc/sortie 2>&1 < /dev/null; RC=$?; }
camera_base; S0=$(etat_data)
for marque in /data/qp/qp-guard /media/oqc/installer.sh; do
  mkdir -p "$(dirname $marque)"; : > $marque
  for s in deploy install_boot configure; do
    lancer $s
    bon "$s.sh, camera avec $marque : refus, outil a utiliser cite, rien de change" '[ $RC != 0 ] && grep "^ERREUR" /pc/sortie | grep -q "mettre-a-niveau\|reglage.sh" && [ "$(etat_data)" = "$S0" ] && [ ! -e /media/openqiarad.new ]'
    camera_base
  done
  rm -f $marque
done
: > /tmp/banc/ssh-coupe
for s in install_boot configure; do lancer $s; bon "$s.sh, camera injoignable : arret" '[ $RC != 0 ] && [ "$(etat_data)" = "$S0" ]'; done
rm -f /tmp/banc/ssh-coupe
lancer configure
bon "configure.sh, camera du projet d'origine : ecrit la configuration, comme avant" '[ $RC = 0 ] && grep -q "\"homekit\"" /data/openqiara.json'
echo FIN
