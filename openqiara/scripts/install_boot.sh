#!/bin/bash
# Install boot.sh on the camera and hook it into rcS.real
#
# ATTENTION : script du projet OpenQiara d'origine. Sur une camera installee par OpenQIARA Claude, il remplacerait son script de demarrage sans en garder de copie :
# il refuse alors de continuer. Outil a utiliser : installation/mettre-a-niveau.sh.

set -euo pipefail

CAM_HOST="${CAM_HOST:?CAM_HOST required (camera IP)}"
SSH_KEY="${SSH_KEY:-$HOME/.ssh/id_ed25519}"
SSH_CMD="ssh -i ${SSH_KEY} root@${CAM_HOST}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# Camera installee par OpenQIARA Claude : refus (S-17).
if ! dist=$($SSH_CMD 'if [ -e /data/qp/qp-guard ] || [ -e /media/oqc/installer.sh ]; then echo oui; else echo non; fi'); then
	echo "ERREUR : camera $CAM_HOST injoignable par SSH : rien n'a ete change." >&2; exit 1
fi
if [ "$dist" != non ]; then
	echo "ERREUR : cette camera a ete installee par OpenQIARA Claude. Ce script du projet d'origine remplacerait son script de demarrage sans en garder de copie. Rien n'a ete change. Pour la mettre a jour : installation/mettre-a-niveau.sh." >&2; exit 1
fi

echo "==> Copying boot.sh to camera ${CAM_HOST}..."
cat "${SCRIPT_DIR}/camera_boot.sh" | ${SSH_CMD} 'cat > /data/boot.sh'

echo "==> Making boot.sh executable..."
${SSH_CMD} "chmod +x /data/boot.sh"

echo "==> Hooking into rcS.real..."
${SSH_CMD} "
  if ! grep -q '/data/boot.sh' /etc/init.d/rcS.real; then
    mount -o remount,rw /
    cat >> /etc/init.d/rcS.real <<'BOOTEOF'

# === OpenQiara autostart ===
[ -x /data/boot.sh ] && /data/boot.sh &
BOOTEOF
    mount -o remount,ro /
    echo 'rcS.real patched.'
  else
    echo 'rcS.real already patched, skipping.'
  fi
"

echo "==> Done."
