#!/bin/bash
# Write openqiara.json config to the camera via SSH.
#
# Usage:
#   CAM_HOST=192.168.1.50 SSH_KEY=~/.ssh/id_ed25519 \
#   MQTT_BROKER=tcp://192.168.1.10:1883 \
#   MQTT_USER=openqiara MQTT_PASS=changeme \
#   HOMEKIT_PIN=00102003 \
#   ./scripts/configure.sh
#
# ATTENTION : script du projet OpenQiara d'origine. Sur une camera installee par OpenQIARA Claude, il effacerait ses reglages (video H.265, alarme) et activerait HomeKit :
# il refuse alors de continuer. Outil a utiliser : la page web de la camera, ou /media/oqc/reglage.sh.

set -euo pipefail

CAM_HOST="${CAM_HOST:?CAM_HOST required (camera IP)}"
SSH_KEY="${SSH_KEY:-$HOME/.ssh/id_ed25519}"
MQTT_BROKER="${MQTT_BROKER:?MQTT_BROKER required (e.g. tcp://192.168.1.10:1883)}"
MQTT_USER="${MQTT_USER:-openqiara}"
MQTT_PASS="${MQTT_PASS:-}"
HOMEKIT_PIN="${HOMEKIT_PIN:-00102003}"

SSH_CMD="ssh -i ${SSH_KEY} root@${CAM_HOST}"

# Camera installee par OpenQIARA Claude : refus (S-17).
if ! dist=$($SSH_CMD 'if [ -e /data/qp/qp-guard ] || [ -e /media/oqc/installer.sh ]; then echo oui; else echo non; fi'); then
	echo "ERREUR : camera $CAM_HOST injoignable par SSH : rien n'a ete change." >&2; exit 1
fi
if [ "$dist" != non ]; then
	echo "ERREUR : cette camera a ete installee par OpenQIARA Claude. Ce script du projet d'origine effacerait ses reglages (video H.265, alarme) et activerait HomeKit. Rien n'a ete change. Pour changer un reglage : la page web de la camera, ou sh /media/oqc/reglage.sh sur la camera." >&2; exit 1
fi

echo "==> Writing openqiara.json to camera ${CAM_HOST}..."

${SSH_CMD} 'cat > /data/openqiara.json' <<CONFIGEOF
{
  "mqtt": {
    "broker": "${MQTT_BROKER}",
    "username": "${MQTT_USER}",
    "password": "${MQTT_PASS}",
    "topic_prefix": "openqiara"
  },
  "homekit": {
    "enabled": true,
    "pin": "${HOMEKIT_PIN}",
    "name": "OpenQiara"
  },
  "admin": {}
}
CONFIGEOF

echo "==> Done. Config written."
