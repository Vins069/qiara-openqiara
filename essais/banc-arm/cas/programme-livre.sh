#!/bin/bash
# Le programme ARM livre (celui du zip, ou PROGRAMME=...), execute par qemu : il demarre, sert la page, arme et fait sonner.
. "$BANC_ICI/cas/commun.inc"
R=$ROOT; cp "$BANC_S/programme" $R/data/openqiarad; chmod 755 $R/data/openqiarad
v=$(chroot $R /data/openqiarad -version 2>&1); bon "il donne sa version : $v" 'echo "$v" | grep -q -- "-claude-v"'
for c in fbxbusctl fbxupstartctl reboot; do printf '#!/bin/sh\nexit 0\n' > $R/usr/bin/$c; chmod 755 $R/usr/bin/$c; done
cat > $R/data/openqiara.json <<'J'
{"mqtt":{"broker":""},"web":{"enabled":true},"alarm":{"mode":"standalone"},"video":{"codec":"h265","bitrate":2500000,"gop_denum":1},
"rtsp":{"enabled":true},"sensors":[{"id":2,"type":"PIR","model":"","instant":true,"radio":{"addr":2,"uid":"a2","system_index":0}},
{"id":3,"type":"SRN","model":"","radio":{"addr":3,"uid":"a3","system_index":1}}]}
J
mkfifo /tmp/cmd; "$BANC_S/bancmcu" < /tmp/cmd > /tmp/mcu.log 2>&1 & exec 9> /tmp/cmd; sleep 0.5
chroot $R /data/openqiarad -web 127.0.0.1:8080 > /tmp/oq.log 2>&1 & p=$!
for i in $(seq 1 60); do grep -q "alarm engine started" /tmp/oq.log && break; sleep 0.5; done
bon "il demarre et l'alarme est prete" 'grep -q "alarm engine started" /tmp/oq.log'
bon "la page repond" 'curl -s --noproxy "*" -m 10 http://127.0.0.1:8080/ | grep -qi "<html"'
bon "il s'arme par la page" 'curl -s --noproxy "*" -m 10 -XPOST -d "{\"action\":\"arm_away\"}" http://127.0.0.1:8080/api/v1/commands/alarm | grep -q "\"ok\":true"'
sleep 1; echo "pir 0" >&9; sleep 2; bon "mouvement : ordre de sonner envoye a la sirene" 'grep -q "vers=3 charge=550505$" /tmp/mcu.log'
bon "aucune panne au journal" '! grep -qE "panic|fatal error|SIG[A-Z]+:" /tmp/oq.log'
echo "  memoire (qemu compris, sans valeur pour la camera) : $(grep VmRSS /proc/$p/status | tr -s '\t ' ' ')"
[ "$fail" = 0 ] || tail -20 /tmp/oq.log
kill $p; wait $p 2>/dev/null; exec 9>&-; summary
