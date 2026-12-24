# E2-06 : le rapport d'installation dit quelle version est en service. Il ne dit plus « installation reussie » quand
# QIARA Plus a annule l'essai et remis la version precedente. Et le cas nominal sans QIARA Plus, de bout en bout.
. /banc/commun.sh
camera_base; demarrer; deposer tient oui
mkdir -p /media/720p/2025-10-01; dd if=/dev/zero of=/media/720p/2025-10-01/a.ts bs=1M count=60 2>/dev/null
V19C=$(sha256sum < /media/oqc/openqiarad-claude-v19-compact)
installeur
bon "installation sans QIARA Plus : V19 en place, redemarrage ordonne une fois" '[ "$(sha256sum < /data/openqiarad)" = "$V19C" ] && [ "$(grep -c reboot /tmp/banc/appels)" = 1 ] && [ "$(etat)" = redemarrage ]'
bon "V19 en marche, temoin de remplacement retire" 'en_marche && [ "$(version_en_marche)" = v19 ] && [ ! -e /media/oqc/sauvegarde/remplacement-en-cours ]'
bon "menage demande : dossier vide, garde, accord remis a non" '[ -d /media/720p ] && [ -z "$(ls -A /media/720p)" ] && grep -q "^MENAGE_720P=non" /media/oqc/installation.conf'
OQC_WAIT_MAX=5 installeur   # apres le « redemarrage » : verification
bon "rapport : version en service = V19" 'grep -q "^OK   version en service : OpenQIARA Claude V19" /media/oqc/rapport.txt'
bon "rapport : menage fait" 'grep -q "^OK   anciens enregistrements" /media/oqc/rapport.txt'

# avec QIARA Plus : lanceur en /data/openqiarad, version dans un emplacement
qp() { # qp <emplacement en service> <binaire qui s'y trouve>
  rm -rf /data/qp /media/qp; mkdir -p /data/qp/state /data/qp/slots/factory /media/qp/slots/good /media/qp/slots/prev /media/qp/slots/new
  pkill -f boucle-de-boot 2>/dev/null; pkill -9 openqiarad 2>/dev/null; rm -f /data/openqiarad   # un binaire en marche ne se reecrit pas
  printf '#!/bin/sh\n# lanceur QIARA Plus (banc)\n' > /data/openqiarad; chmod 755 /data/openqiarad; : > /data/qp/qp-guard
  [ "$(head -c 2 /data/openqiarad)" = "#!" ] || echo "ECHEC banc : lanceur QIARA Plus non pose"
  echo "$1" > /data/qp/state/running_slot
  case "$1" in factory) cp "$2" /data/qp/slots/factory/openqiarad;; *) cp "$2" "/media/qp/slots/$1/openqiarad";; esac
  rm -f /media/oqc/rapport.txt; : > /media/oqc/A-VERIFIER
}
verifier() { OQC_WAIT_MAX=5 installeur verifier; }
qp good /media/oqc/openqiarad-claude-v19; verifier
bon "QIARA Plus, emplacement good = V19 : dit en service" 'grep -q "^OK   QIARA Plus installe : emplacement en service good" /media/oqc/rapport.txt && grep -q "^OK   version en service : OpenQIARA Claude V19" /media/oqc/rapport.txt'
qp factory /media/oqc/openqiarad-claude-v19-compact; verifier
bon "QIARA Plus, secours factory = V19 compacte : dit en service" 'grep -q "^OK   version en service : OpenQIARA Claude V19" /media/oqc/rapport.txt'
qp prev /banc/faux-ancien-tient; echo "annule : retour a la version precedente" > /data/qp/state/last_update_result; verifier
bon "essai annule par QIARA Plus : le rapport le dit" 'grep -q "^KO   la version en service n.est pas OpenQIARA Claude V19" /media/oqc/rapport.txt'
bon "essai annule : jamais « installation reussie », etat avec reserves" '! grep -q "installation reussie" /media/oqc/rapport.txt && grep -q "^RESULTAT : a verifier" /media/oqc/rapport.txt && etat | grep -q "reserves"'
bon "aucun message d'erreur du shell dans le rapport" '! grep -qiE "not found|No such file|syntax|unexpected" /media/oqc/rapport.txt'
echo "--- dernier rapport :"; cat /media/oqc/rapport.txt
echo FIN
