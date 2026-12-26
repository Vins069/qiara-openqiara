#!/bin/sh
# verifier-paquet.sh : le zip livre correspond-il a l'arbre des sources ? A lancer avant toute publication ;
# construire-paquet.sh le lance lui-meme a la fin. (Audit de la V19, constats E1-01, E2-01, E2-11 et E3-01 : un zip
# construit avant les dernieres corrections etait reste dans le depot.)
#   sh outils/verifier-paquet.sh [depot] [zip]     defauts : le depot de ce script, <depot>/paquet/OpenQIARA-Claude-V20.zip
# Un binaire au numero 0 est une construction d'essai : le paquet est controle de la meme facon, « ESSAI » est ecrit a la ligne
# du numero et a la derniere ligne, et il ne se publie pas.
# Lecture seule : le zip est decompresse dans un dossier temporaire. Code de retour 0 si tout concorde.
# Il compare les fichiers du zip aux sources fichier par fichier. Pour le binaire, il controle le numero de mise a jour
# signee et que le script de demarrage embarque est celui des sources ; l'egalite octet pour octet avec une
# reconstruction se prouve en reconstruisant (meme date, meme numero : l'empreinte est reproductible).
set -u
DEPOT=$(cd "${1:-$(dirname "$0")/..}" && pwd) || exit 2
N=20   # la version : ici et dans construire-paquet.sh
V=OpenQIARA-Claude-V$N; PROG=openqiarad-claude-v$N
ZIP=${2:-$DEPOT/paquet/$V.zip}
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
B=$P/camera/$PROG
SEQ=$(LC_ALL=C grep -a -o 'OQSEQ=[0-9]*;' "$B" 2>/dev/null | sort -u | tr -d '\n'); ESSAI=""
case "$SEQ" in
  "OQSEQ=$N;") bon "binaire : numero de mise a jour signee $N";;
  "OQSEQ=0;") ESSAI=" ; PAQUET D'ESSAI (numero 0) : ne pas publier"; bon "binaire : ESSAI, numero 0 (construction non signee, a refaire au numero $N avant de publier)";;
  *) mauvais "binaire : numero de mise a jour signee $N attendu (ou 0 pour un essai), lu : ${SEQ:-aucun}";;
esac
if python3 -I -c 'import sys; sys.exit(0 if open(sys.argv[1],"rb").read().find(open(sys.argv[2],"rb").read()) >= 0 else 1)' "$B" "$DEPOT/openqiara/scripts/camera_boot.sh"; then
  bon "binaire : le boot.sh embarque est celui des sources ($(sha "$DEPOT/openqiara/scripts/camera_boot.sh" | cut -c1-12))"
else mauvais "binaire : il n'embarque pas le boot.sh des sources (binaire construit avant la derniere modification de camera_boot.sh ?)"; fi
# 5. le script de demarrage : fins de ligne, premiere ligne, et pas un ancien script de bootsh.Published
if LC_ALL=C grep -q "$(printf '\r')" "$P/camera/boot.sh"; then mauvais "camera/boot.sh contient des fins de ligne Windows (CRLF) : la camera ne demarrerait plus"; else bon "camera/boot.sh : fins de ligne LF"; fi
[ "$(head -n 1 "$P/camera/boot.sh")" = '#!/bin/bash' ] && bon "camera/boot.sh : premiere ligne #!/bin/bash" || mauvais "camera/boot.sh : premiere ligne inattendue"
# un script inchange depuis une version publiee y est deja, sous la derniere : normal (« a jour » pour le programme). Sous
# une version plus ancienne, c'est un vieux script revenu par erreur
L=$DEPOT/openqiara/internal/bootsh/bootsh.go; VB=$(sed -n "s/^.*\"$(sha "$P/camera/boot.sh")\": *\"V\([0-9]*\)\".*/\1/p" "$L" | head -n 1)
VD=$(sed -n 's/^.*"[0-9a-f]\{64\}": *"V\([0-9]*\)".*/\1/p' "$L" | sort -n | tail -n 1)
# toute etiquette doit se lire (« V » et un nombre) : sinon « pas liste » ou « la plus recente » pourrait etre faux
NL=$(grep -c '"[0-9a-f]\{64\}"' "$L"); NV=$(grep -c '"[0-9a-f]\{64\}": *"V[0-9][0-9]*"' "$L")
if [ -z "$VD" ] || [ "$NL" != "$NV" ]; then mauvais "liste bootsh.Published illisible ($NV etiquettes lues sur $NL)"
elif [ -z "$VB" ]; then bon "le boot.sh du paquet n'est pas liste dans bootsh.Published"
elif [ "$VB" = "$VD" ]; then bon "le boot.sh du paquet est celui de la V$VB, la plus recente de bootsh.Published"
else mauvais "le boot.sh du paquet est celui de la V$VB dans bootsh.Published, qui en connait un plus recent (V$VD)"; fi
# 6. version compacte : meme binaire, compresse (UPX)
if command -v upx >/dev/null 2>&1; then
  cp "$P/camera/$PROG-compact" "$T/c" && upx -q -d "$T/c" >/dev/null 2>&1
  if cmp -s "$T/c" "$B"; then bon "version compacte : decompressee, elle est identique au binaire complet"; else mauvais "version compacte : ce n'est pas le binaire complet compresse"; fi
fi
# 7. scripts Windows : UTF-8 avec marque d'ordre des octets, fins de ligne CRLF (Windows PowerShell 5.1)
for f in Mettre-a-niveau.ps1 Preparer-carte-SD.ps1; do
  if [ "$(head -c 3 "$P/$f" | od -An -tx1 | tr -d ' ')" = efbbbf ] && [ "$(LC_ALL=C grep -c "$(printf '\r')\$" "$P/$f")" = "$(wc -l < "$P/$f" | tr -d ' ')" ]; then bon "$f : UTF-8 avec BOM, CRLF"; else mauvais "$f : encodage ou fins de ligne inattendus"; fi
done
# 8. le script de demarrage du paquet est lu sans erreur par bash (son shell, celui qui le controle sur la camera)
if bash -n "$P/camera/boot.sh" 2>/dev/null; then bon "camera/boot.sh : lu sans erreur par bash -n"; else mauvais "camera/boot.sh : refuse par bash -n"; fi
# 9. un seul paquet : aucun autre zip ni binaire, de cette version ou d'une ancienne, dans les fichiers suivis par git
if command -v git >/dev/null 2>&1 && git -C "$DEPOT" rev-parse --git-dir >/dev/null 2>&1; then
  autres=$(git -C "$DEPOT" ls-files | grep -E 'openqiarad-claude-v[0-9]|\.zip$' | grep -vxF "paquet/$V.zip" || true)
  if [ -z "$autres" ]; then bon "depot : aucun autre binaire ni zip suivi par git"; else mauvais "depot : autres binaires ou zip suivis par git : $(echo $autres)"; fi
fi
echo "== $n controles, $ko ecart(s)$ESSAI"
[ "$ko" = 0 ]
