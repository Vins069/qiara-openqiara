# S-11 : services du cloud. Une copie de securite interrompue ne doit jamais passer pour entiere, ni etre remise sur la
# partition systeme (elle contient aussi la fiche du Wi-Fi, hlconnman).
. /banc/commun.sh
D=/pc/fbxupstart.d; S=/media/oqc/sauvegarde/services-cloud; mkdir -p /media/oqc/sauvegarde
fiches() { rm -rf $D "$S"*; mkdir -p $D; local f; for f in downloader srt-daemon hls-1080p fbxhome dnsmasq hlconnman hlcamd; do
  { echo "-- fiche $f"; echo "signals = { 'net-up' }"; echo "event.start = 'boot'"; i=0; while [ $i -lt 30 ]; do echo "ligne $i de $f"; i=$((i + 1)); done; } > $D/$f; done; ORIG=$(tout); }
tout() { ( cd $D && sha256sum * ); }
svc() { cam "SVC_D=$D SVC_MOUNT=true SVC_S=$S sh /banc/paquets/tient/camera/services-cloud.sh $1" > /pc/sortie 2>&1; RC=$?; }
fiches; svc neutraliser
bon "neutralisation : declencheurs retires, Wi-Fi intact, copie entiere" '[ $RC = 0 ] && ! grep -q "^signals" $D/downloader && grep -q "^signals" $D/hlconnman && [ "$(cd $S/fbxupstart.d && sha256sum *)" = "$ORIG" ]'
svc retour
bon "retour : toutes les fiches d'origine" '[ $RC = 0 ] && [ "$(tout)" = "$ORIG" ] && [ ! -d $S ]'
echo "--- copie interrompue par une coupure (arret brutal pendant cp)"
fiches; fausse cp 'case "$*" in *services-cloud*) for a in "$@"; do d=$a; done; [ -d "$d" ] && head -c 9 '$D'/hlconnman > "$d/hlconnman"; kill -9 $PPID; exit 1;; esac; exec /usr/bin/cp "$@"'
svc neutraliser; vraie cp
bon "coupure simulee : la fiche en service n'a pas change" '[ "$(tout)" = "$ORIG" ]'
svc neutraliser
bon "S-11, passage suivant : la copie est refaite en entier, la neutralisation se fait" '[ $RC = 0 ] && ! grep -q "^signals" $D/downloader && [ "$(cd $S/fbxupstart.d && sha256sum *)" = "$ORIG" ]'
svc retour
bon "S-11, puis retour : fiches d'origine" '[ "$(tout)" = "$ORIG" ]'
echo "--- copie tronquee laissee par une version precedente (sans liste d'empreintes)"
fiches; mkdir -p $S/fbxupstart.d; cp $D/* $S/fbxupstart.d/; head -c 9 $D/hlconnman > $S/fbxupstart.d/hlconnman; sed -i 's/^signals/-- x signals/' $D/downloader
svc retour
bon "S-11, retour : la fiche du Wi-Fi n'est pas remplacee par la copie tronquee, et c'est dit" '[ "$(sha256sum < $D/hlconnman)" = "$(printf "%s\n" "$ORIG" | sed -n "s/  hlconnman$/  -/p")" ] && grep ECHEC /pc/sortie | grep -q hlconnman && [ $RC != 0 ]'
bon "les fiches dont la copie est bonne sont remises, la copie de securite est gardee" 'grep -q "^signals" $D/downloader && [ -d $S/fbxupstart.d ]'
echo "--- copie abimee apres coup (empreintes presentes)"
fiches; svc neutraliser; sed -i 's/ligne 3 de/ligne X de/' $S/fbxupstart.d/downloader; AV=$(sha256sum < $D/downloader); svc retour
bon "S-11, copie differente de ses empreintes : refusee, dit" '[ $RC != 0 ] && [ "$(sha256sum < $D/downloader)" = "$AV" ] && grep ECHEC /pc/sortie | grep -q downloader'
echo FIN
