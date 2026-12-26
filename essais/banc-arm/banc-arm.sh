#!/usr/bin/env bash
# banc-arm.sh : QIARA Plus et le programme livre, joues par des programmes ARM (qemu), sans camera.
#   bash essais/banc-arm/banc-arm.sh                 les 13 suites de qiara-plus/test, puis les cas de cas/ (environ 25 min)
#   bash essais/banc-arm/banc-arm.sh test-setup ...  seulement ces suites ou ces cas
#   bash essais/banc-arm/banc-arm.sh --suites | --cas | --preparer | --liste
# La « camera » : bash 5.2 et BusyBox 1.36 en ARMv7, executes par qemu dans un espace prive (racine, /tmp, processus,
# reseau). Rien n'est installe ni declare sur la machine, et root n'est pas necessaire.
# Il faut Linux 6.7 ou plus (binfmt_misc par espace utilisateur), qemu-user-static (Debian, Ubuntu), dpkg-deb, unzip, Go.
#   BANC_ARM_CACHE=<dossier>  paquets ARM et fausses applications (defaut : ~/.cache/openqiara-banc-arm). Les quatre
#                             paquets Ubuntu 24.04 y sont telecharges s'ils manquent, puis controles par leur empreinte.
#   PROGRAMME=<fichier>       programme ARM a essayer dans le cas programme-livre (defaut : celui du zip de paquet/)
#   OQ_DEFAUTS=stricts        les defauts connus comptent comme des echecs ; BANC_VERBEUX=1 : toutes les sorties
#   BANC_SORTIES=<dossier>    les sorties y sont gardees ; BANC_JOBS=<n> : suites jouees en meme temps (defaut 2)
# Mode d'emploi et limites : LISEZ-MOI.md. Code de sortie : 0 si tout passe.
set -u
ICI=$(cd "$(dirname "$0")" && pwd); DEPOT=$(cd "$ICI/../.." && pwd); BANC_QPT=$DEPOT/qiara-plus/test
CACHE=${BANC_ARM_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/openqiara-banc-arm}
case "$DEPOT/ $CACHE/" in /tmp/*|*" /tmp/"*) echo "le depot et BANC_ARM_CACHE doivent etre hors de /tmp (le banc y met son propre /tmp)"; exit 2;; esac
SUITES=(); for f in "$BANC_QPT"/test-*.sh; do SUITES+=("$(basename "$f" .sh)"); done
CAS=(); for f in "$ICI"/cas/*.sh; do CAS+=("$(basename "$f" .sh)"); done
FAIRE=(); PREPARER=
for a in "$@"; do case "$a" in
  --suites) FAIRE+=("${SUITES[@]}");; --cas) FAIRE+=("${CAS[@]}");; --preparer) PREPARER=1;;
  --liste) printf '%s\n' "${SUITES[@]}" "${CAS[@]}"; exit 0;;
  *) [ -f "$BANC_QPT/$a.sh" ] || [ -f "$ICI/cas/$a.sh" ] || { echo "suite ou cas inconnu : $a"; exit 2; }; FAIRE+=("$a");;
esac; done
[ ${#FAIRE[@]} -gt 0 ] || [ -n "$PREPARER" ] || FAIRE=("${SUITES[@]}" "${CAS[@]}")
BINFMT=/usr/libexec/qemu-binfmt/arm-binfmt-P
for c in unshare qemu-arm-static dpkg-deb unzip go sha256sum; do command -v $c >/dev/null || { echo "$c absent"; exit 2; }; done
[ -x $BINFMT ] || { echo "$BINFMT absent (paquet qemu-user-static de Debian ou d'Ubuntu)"; exit 2; }

# --- preparation : racine ARM et fausses applications, gardees d'une fois a l'autre
mkdir -p "$CACHE/deb" "$CACHE/fakeapp" || exit 2
MIROIR=http://ports.ubuntu.com/ubuntu-ports/pool/main
while read -r sha chemin; do
  f=$CACHE/deb/${chemin##*/}
  [ -f "$f" ] || { echo "telechargement : ${chemin##*/}"; curl -fsSL -o "$f.part" "$MIROIR/$chemin" && mv "$f.part" "$f"; } || { echo "telechargement impossible : $MIROIR/$chemin"; exit 2; }
  [ "$(sha256sum < "$f" | cut -d' ' -f1)" = "$sha" ] || { echo "empreinte inattendue : $f (le retirer puis relancer)"; exit 2; }
done <<'FIN'
09e26292c6ebc2edc2187f78b15c342c9c8938bed4145ebaf1ae90372cf4cbd6 b/bash/bash_5.2.21-2ubuntu4_armhf.deb
fdcc7a041fa4c652aa8914bf79559703ea226f8516e63279e85b8a0dfc4aac76 b/busybox/busybox-static_1.36.1-6ubuntu3_armhf.deb
77aa11468315dc1241e24d7963d01512f81541e64d960c9d7685c380fb490b50 g/glibc/libc6_2.39-0ubuntu8_armhf.deb
67af06075c1715fe0b6962bbfeb77ac23c2b1d29f2fe04f688c57edf623b6bf6 n/ncurses/libtinfo6_6.4+20240113-1ubuntu2_armhf.deb
FIN
if [ ! -e "$CACHE/arm/complet" ]; then
  mkdir -p "$CACHE/arm" && for f in "$CACHE"/deb/*.deb; do dpkg-deb -x "$f" "$CACHE/arm" || exit 2; done; : > "$CACHE/arm/complet"
fi
# cinq fausses applications : saine (deux versions et celle d'origine), qui sort aussitot, qui n'ecrit jamais sa sante
construire() { ( cd "$ICI/fausse-application" && GOFLAGS=-mod=mod CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -buildvcs=false -trimpath -ldflags "-X main.version=$2 -X main.mode=$3" -o "$CACHE/fakeapp/$1" . ); }
construire fakeapp v1 sain && construire fakeapp-v0 v0 sain && construire fakeapp-v2 v2 sain && construire fakeapp-crash v2 crash && construire fakeapp-hang v2 fige \
  || { echo "construction de la fausse application impossible"; exit 2; }
S=$(mktemp -d "$CACHE/sorties.XXXXXX") || exit 2; trap 'rm -rf "${S:?}"' EXIT
case " ${FAIRE[*]:-} " in *" programme-livre "*)
  if [ -n "${PROGRAMME:-}" ]; then cp "$PROGRAMME" "$S/programme"; else unzip -p "$(ls "$DEPOT"/paquet/OpenQIARA-Claude-V*.zip | tail -n 1)" '*/camera/openqiarad-claude-v[0-9][0-9]' > "$S/programme"; fi
  [ -s "$S/programme" ] && ( cd "$DEPOT/openqiara" && CGO_ENABLED=0 go build -buildvcs=false -o "$S/bancmcu" ./cmd/bancmcu ) || { echo "programme ARM ou bancmcu introuvable"; exit 2; };;
esac
case " ${FAIRE[*]:-} " in *" passage-versions "*)
  ( cd "$DEPOT/openqiara" && CGO_ENABLED=0 go build -buildvcs=false -o "$S/bancmcu" ./cmd/bancmcu ) && bash "$ICI/preparer-passage.sh" "$S" || { echo "preparation du passage V19 -> V20 impossible"; exit 2; };;
esac
[ -z "$PREPARER" ] || { echo "banc pret dans $CACHE"; [ ${#FAIRE[@]} -gt 0 ] || exit 0; }

un() { # un <suite ou cas> : dans une camera ARM neuve
  local f=$BANC_QPT/$1.sh; [ -f "$f" ] || f=$ICI/cas/$1.sh
  env -u QP -u QPT BANC_CACHE=$CACHE BANC_S=$S BANC_QPT=$BANC_QPT BANC_ICI=$ICI BANC_BINFMT=$BINFMT unshare -U -r -m -p -n -f --kill-child --mount-proc bash -c '
    set -e
    ip link set lo up 2>/dev/null || true
    # qemu est declare pour cet espace seulement
    mount -t binfmt_misc none /proc/sys/fs/binfmt_misc
    printf "%s" ":qarm:M::\x7fELF\x01\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x28\x00:\xff\xff\xff\xff\xff\xff\xff\x00\xff\xff\xff\xff\xff\xff\xff\xff\xfe\xff\xff\xff:$BANC_BINFMT:PF" > /proc/sys/fs/binfmt_misc/register
    mount -t tmpfs tmpfs /tmp
    R=/tmp/camroot; mkdir -p $R/{bin,sbin,usr/bin,usr/sbin,usr/lib,proc,dev,sys,tmp,data,media,var/run,etc,root}
    cp -r "$BANC_CACHE/fakeapp" /tmp/fakeapp
    cp -a "$BANC_CACHE/arm/usr/lib/." $R/usr/lib/; [ ! -d "$BANC_CACHE/arm/lib" ] || cp -a "$BANC_CACHE/arm/lib/." $R/usr/lib/
    ln -s usr/lib $R/lib; [ -e $R/usr/lib/ld-linux-armhf.so.3 ] || ln -s arm-linux-gnueabihf/ld-linux-armhf.so.3 $R/usr/lib/
    cp "$BANC_CACHE/arm/usr/bin/bash" "$BANC_CACHE/arm/usr/bin/busybox" $R/bin/
    for a in $(qemu-arm-static $R/bin/busybox --list); do case $a in timeout|sh|bash|busybox|nohup|dmesg) continue;; esac; ln -s /bin/busybox $R/bin/$a; done
    # /bin/sh est le vrai bash, comme sur la camera ; BusyBox (ash) appellerait ses propres commandes sans lire le PATH,
    # et les fausses commandes des suites ne serviraient pas
    ln -s bash $R/bin/sh
    # nohup de BusyBox relance sh comme commande interne, ce que qemu ne sait pas faire ; dmesg est interdit ici
    printf "#!/bin/sh\ntrap \"\" HUP\nexec \"\$@\"\n" > $R/bin/nohup; printf "#!/bin/sh\necho \"[0.0] banc\"\n" > $R/bin/dmesg; chmod 755 $R/bin/nohup $R/bin/dmesg
    mount --rbind /proc $R/proc; mount --rbind /dev $R/dev
    mount -t tmpfs tmpfs $R/media; mount -t tmpfs tmpfs $R/tmp        # de vrais montages, pour df
    [ "$(chroot $R /bin/uname -m)" = armv7l ] || { echo "ECHEC le shell de la camera ne tourne pas en ARM"; exit 3; }
    set +e; export QP_BENCH_ROOT=$R
    timeout -k 5 1500 bash "$1"
  ' _ "$f" > "$S/$1.txt" 2>&1
  echo "code=$?" >> "$S/$1.txt"
}
for x in "${FAIRE[@]}"; do
  while [ "$(jobs -rp | wc -l)" -ge "${BANC_JOBS:-2}" ]; do sleep 0.5; done
  un "$x" &
done; wait
T=0; E=0; D=0; TS=0; TA=0
for x in "${FAIRE[@]}"; do
  f=$S/$x.txt
  # On compte les controles joues, ligne par ligne. Le total annonce par test-v5 et test-videogone est faux : ces deux suites
  # reutilisent la variable du compteur, et celui de test-videogone (10 ou 11) depend de la vitesse de la machine.
  n=$(grep -cE '^ *ok +:' "$f"); k=$(grep -cE '^ *ECHEC' "$f"); d=$(grep -c '^  CONNU' "$f"); fini=ok
  a=$(sed -n 's/^=== \([0-9]*\) controles.*/\1/p' "$f" | tail -n 1)
  grep -qE '^=== [0-9]+ controles, 0 echec' "$f" && grep -q '^code=0$' "$f" && [ "$n" != 0 ] || { [ "$k" != 0 ] || k=1; fini=NON; }
  printf '%-22s %3d controles, %d echec(s), %d defaut(s) connu(s)%s\n' "$x" $((n + k + d)) "$k" "$d" "$([ $fini = ok ] || echo '  <-- a voir')"
  grep '^  CONNU' "$f"
  if [ "$k" != 0 ] || [ -n "${BANC_VERBEUX:-}" ]; then sed 's/^/      | /' "$f"; fi
  T=$((T + n + k + d)); E=$((E + k)); D=$((D + d)); [ ! -f "$BANC_QPT/$x.sh" ] || { TS=$((TS + n + k)); TA=$((TA + ${a:-0})); }
done
if [ -n "${BANC_SORTIES:-}" ]; then mkdir -p "$BANC_SORTIES" && cp "$S"/*.txt "$BANC_SORTIES/"; fi
if [ "${OQ_DEFAUTS:-}" = stricts ]; then E=$((E + D)); echo "(OQ_DEFAUTS=stricts : les defauts connus comptent comme des echecs)"; fi
echo "=== $T controles, $E echec(s), $D defaut(s) connu(s) ; dont suites de qiara-plus/test : $TS (356 pour les 13 de la V19 ; elles en annoncent $TA, soit 340 ou 341) ==="; [ "$E" = 0 ]
