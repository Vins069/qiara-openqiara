#!/bin/sh
# verifier-paquet.sh : le zip livre correspond-il a l'arbre des sources ? A lancer avant toute publication ;
# construire-paquet.sh le lance lui-meme a la fin. (Audit de la V19, constats E1-01, E2-01, E2-11 et E3-01 : un zip
# construit avant les dernieres corrections etait reste dans le depot.)
#   sh outils/verifier-paquet.sh [depot] [zip]     defauts : le depot de ce script, <depot>/paquet/OpenQIARA-Claude-V19.zip
# Lecture seule : le zip est decompresse dans un dossier temporaire. Code de retour 0 si tout concorde.
# Il compare les fichiers du zip aux sources fichier par fichier. Pour le binaire, il controle le numero de mise a jour
# signee et que le script de demarrage embarque est celui des sources ; l'egalite octet pour octet avec une
# reconstruction se prouve en reconstruisant (meme date, meme numero : l'empreinte est reproductible).
set -u
DEPOT=$(cd "${1:-$(dirname "$0")/..}" && pwd) || exit 2
ZIP=${2:-$DEPOT/paquet/OpenQIARA-Claude-V19.zip}
V=OpenQIARA-Claude-V19
T=$(mktemp -d "${TMPDIR:-/tmp}/verifpaquet.XXXXXX") || exit 2
trap 'rm -rf "$T"' EXIT
n=0; ko=0
bon() { n=$((n + 1)); echo "  ok    $1"; }
mauvais() { n=$((n + 1)); ko=$((ko + 1)); echo "  ECART $1"; }
sha() { sha256sum "$1" | cut -d' ' -f1; }
unzip -q "$ZIP" -d "$T" || { echo "zip illisible : $ZIP"; exit 2; }
P=$T/$V
[ -d "$P/camera" ] || { echo "dossier $V/camera absent du zip"; exit 2; }
echo "== $ZIP"
# 1. empreinte publiee a cote du zip
if [ -f "$ZIP.sha256" ] && [ "$(cut -d' ' -f1 "$ZIP.sha256")" = "$(sha "$ZIP")" ]; then bon "empreinte du zip conforme a son fichier .sha256"; else mauvais "empreinte du zip differente de $ZIP.sha256 (ou fichier absent)"; fi
# 2. fichiers copies tels quels depuis les sources
while read -r dans src; do
  if [ ! -f "$P/$dans" ]; then mauvais "$dans absent du zip"
  elif cmp -s "$P/$dans" "$DEPOT/$src"; then bon "$dans identique a $src"
  else mauvais "$dans different de $src (zip $(sha "$P/$dans" | cut -c1-12), sources $(sha "$DEPOT/$src" | cut -c1-12))"; fi
done <<EOF
camera/boot.sh openqiara/scripts/camera_boot.sh
camera/installer.sh camera/oqc/installer.sh
camera/reglage.sh camera/oqc/reglage.sh
camera/services-cloud.sh camera/oqc/services-cloud.sh
camera/qp-setup.sh qiara-plus/dist/qp-setup.sh
commun.sh installation/commun.sh
wifi.sh installation/wifi.sh
preparer-carte-sd.sh installation/preparer-carte-sd.sh
mettre-a-niveau.sh installation/mettre-a-niveau.sh
Mettre-a-niveau.ps1 installation/Mettre-a-niveau.ps1
Preparer-carte-SD.ps1 installation/Preparer-carte-SD.ps1
configuration.txt installation/configuration.txt
LISEZ-MOI.md LISEZ-MOI.md
LICENSE LICENSE
EOF
if diff -r "$P/home-assistant" "$DEPOT/home-assistant" >/dev/null 2>&1; then bon "home-assistant/ identique aux sources"; else mauvais "home-assistant/ different des sources"; fi
# 3. listes d'empreintes du paquet
if ( cd "$P/camera" && sha256sum -c SHA256SUMS >/dev/null 2>&1 ); then bon "camera/SHA256SUMS conforme"; else mauvais "camera/SHA256SUMS non conforme"; fi
if ( cd "$P" && sha256sum -c SHA256SUMS-PAQUET >/dev/null 2>&1 ); then bon "SHA256SUMS-PAQUET conforme"; else mauvais "SHA256SUMS-PAQUET non conforme"; fi
# 4. le binaire : numero de mise a jour signee, et script de demarrage embarque = celui du paquet et des sources
B=$P/camera/openqiarad-claude-v19
if LC_ALL=C grep -a -q 'OQSEQ=19;' "$B"; then bon "binaire : numero de mise a jour signee 19"; else mauvais "binaire : « OQSEQ=19; » absent"; fi
if python3 -I -c 'import sys; sys.exit(0 if open(sys.argv[1],"rb").read().find(open(sys.argv[2],"rb").read()) >= 0 else 1)' "$B" "$DEPOT/openqiara/scripts/camera_boot.sh"; then
  bon "binaire : le boot.sh embarque est celui des sources ($(sha "$DEPOT/openqiara/scripts/camera_boot.sh" | cut -c1-12))"
else mauvais "binaire : il n'embarque pas le boot.sh des sources (binaire construit avant la derniere modification de camera_boot.sh ?)"; fi
# 5. le script de demarrage : fins de ligne, premiere ligne, et pas deja liste comme « ancien » dans bootsh.Published
if LC_ALL=C grep -q "$(printf '\r')" "$P/camera/boot.sh"; then mauvais "camera/boot.sh contient des fins de ligne Windows (CRLF) : la camera ne demarrerait plus"; else bon "camera/boot.sh : fins de ligne LF"; fi
[ "$(head -n 1 "$P/camera/boot.sh")" = '#!/bin/bash' ] && bon "camera/boot.sh : premiere ligne #!/bin/bash" || mauvais "camera/boot.sh : premiere ligne inattendue"
if grep -q "\"$(sha "$P/camera/boot.sh")\"" "$DEPOT/openqiara/internal/bootsh/bootsh.go"; then mauvais "le boot.sh du paquet est liste dans bootsh.Published (il serait remplace par lui-meme)"; else bon "le boot.sh du paquet n'est pas liste dans bootsh.Published"; fi
# 6. version compacte : meme binaire, compresse (UPX)
if command -v upx >/dev/null 2>&1; then
  cp "$P/camera/openqiarad-claude-v19-compact" "$T/c" && upx -q -d "$T/c" >/dev/null 2>&1
  if cmp -s "$T/c" "$B"; then bon "version compacte : decompressee, elle est identique au binaire complet"; else mauvais "version compacte : ce n'est pas le binaire complet compresse"; fi
fi
# 7. scripts Windows : UTF-8 avec marque d'ordre des octets, fins de ligne CRLF (Windows PowerShell 5.1)
for f in Mettre-a-niveau.ps1 Preparer-carte-SD.ps1; do
  if [ "$(head -c 3 "$P/$f" | od -An -tx1 | tr -d ' ')" = efbbbf ] && [ "$(LC_ALL=C grep -c "$(printf '\r')\$" "$P/$f")" = "$(wc -l < "$P/$f" | tr -d ' ')" ]; then bon "$f : UTF-8 avec BOM, CRLF"; else mauvais "$f : encodage ou fins de ligne inattendus"; fi
done
# 8. le script de demarrage du paquet est lu sans erreur par bash (son shell, celui qui le controle sur la camera)
if bash -n "$P/camera/boot.sh" 2>/dev/null; then bon "camera/boot.sh : lu sans erreur par bash -n"; else mauvais "camera/boot.sh : refuse par bash -n"; fi
# 9. un seul binaire V19 : rien d'autre que le zip ne porte un binaire de la V19 dans les fichiers suivis par git
if command -v git >/dev/null 2>&1 && git -C "$DEPOT" rev-parse --git-dir >/dev/null 2>&1; then
  autres=$(git -C "$DEPOT" ls-files | grep -E 'openqiarad-claude-v19|\.zip$' | grep -v '^paquet/OpenQIARA-Claude-V19\.zip$' || true)
  if [ -z "$autres" ]; then bon "depot : aucun autre binaire ni zip de la V19 suivi par git"; else mauvais "depot : autres binaires ou zip suivis par git : $(echo $autres)"; fi
fi
echo "== $n controles, $ko ecart(s)"
[ "$ko" = 0 ]
