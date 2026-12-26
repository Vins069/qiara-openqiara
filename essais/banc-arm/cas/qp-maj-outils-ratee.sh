#!/bin/bash
# Mise a jour des outils de QIARA Plus dont le controle final echoue (S-02 : prevu en V21).
. "$BANC_ICI/cas/commun.inc"
FA=/tmp/fakeapp; D=$T/data; M=$T/media; Q=$D/qp; B=$M/qp
ENVS="QP_DATA=/tmp/qptest/data QP_MEDIA=/tmp/qptest/media QP=/tmp/qptest/data/qp QP_BULK=/tmp/qptest/media/qp QP_RUN=/tmp/qptest/run QP_LOG=/tmp/qptest/data/openqiarad.log QP_TEST=1 QP_PORT=18080 QP_TICK=1 QP_STABLE_SEC=4 QP_MAXFAIL=3 QP_NOBIN_SLEEP=2 QP_DROPBEAR=/tmp/qptest/dropbear QP_LAUNCHER=/tmp/qptest/data/openqiarad QP_SYSRQ=/tmp/qptest/sysrq QP_VERIFY_SEC=60 QP_VERIFY_STABLE=5 PATH=/tmp/qptest/stubs2:/bin:/sbin:/usr/bin:/usr/sbin"
cam() { chroot $ROOT /bin/sh -c "export $ENVS; $1"; }
rm -rf $T; mkdir -p $Q $M $T/run $T/stubs2
cp $FA/fakeapp $D/openqiarad; cp $FA/fakeapp-v0 $M/openqiarad.old; chmod 755 $D/openqiarad $M/openqiarad.old
printf '# post_boot du banc\n' > $D/post_boot.sh; : > $D/openqiarad.log
for c in fbxbusctl fbxupstartctl reboot ping; do printf '#!/bin/sh\nexit 0\n' > $T/stubs2/$c; done; printf '#!/bin/sh\n' > $T/dropbear; chmod 755 $T/stubs2/* $T/dropbear
printf 'TICK=1\nSLOW_SEC=2\nNET_CHECK_SEC=5\nENABLE_WIFI_ACTIONS=0\nENABLE_REBOOT=0\nENABLE_SOC_WDT=0\nGATEWAY=127.0.0.1\nHEALTH_GRACE=3\nHEALTH_STALE=8\nPROMOTE_AFTER=5\nTRIAL_HANG_MAX=2\n' > $Q/guard.conf
cp $QP_DIST/qp-setup.sh $T/qp-setup.sh
cam 'while :; do /tmp/qptest/data/openqiarad -web :18080 -log /tmp/qptest/data/openqiarad.log >/dev/null 2>&1; sleep 2; done' & sleep 2
cam 'sh /tmp/qptest/qp-setup.sh install --yes' > $T/out 2>&1; rc=$?
bon "QIARA Plus installe" '[ $rc = 0 ] && [ -e $Q/qp-guard ]'
echo 'SSH_SECOURS_PORT=2222' >> $Q/guard.conf; mkdir -p $B/incidents/20261201-120000; echo x > $B/incidents/20261201-120000/etat.txt; echo '{}' > $Q/sigupdate.json
printf '\n# version precedente des outils\n' >> $D/openqiarad
ENVS=${ENVS/QP_PORT=18080/QP_PORT=18081}      # le controle final attend un port que personne n'ouvre
cam 'sh /tmp/qptest/qp-setup.sh install --yes' > $T/out 2>&1; rc=$?
bon "la mise a jour des outils echoue, et le dit" '[ $rc != 0 ] && grep -q "controle en echec" $T/out'
sleep 5; bon "une application tourne encore" 'pgrep -f "openqiarad -web" > /dev/null'
defaut S-02 "le surveillant precedent est toujours la" '[ -e $Q/qp-guard ]'
defaut S-02 "guard.conf, incidents et sigupdate.json sont gardes" '[ -e $Q/guard.conf ] && [ -d $B/incidents ] && [ -e $Q/sigupdate.json ]'
summary
