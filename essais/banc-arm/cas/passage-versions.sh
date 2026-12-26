#!/bin/bash
# La vie d'une camera : V19 en service sous QIARA Plus -> la V20 signee s'installe seule -> coupure, alarme armee -> bouton
# « Revenir a la version precedente » -> V19. Vrais programmes ARM, vrai QIARA Plus, faux github.com en HTTPS, cle jetable
# (preparer-passage.sh). Le retour ne marche que si la V19 relit tout ce que la V20 a ecrit (plan, § 6.4).
. "$BANC_ICI/cas/commun.inc"
R=$ROOT; P=$BANC_S/passage; A=http://127.0.0.1
cp "$P/programme-v19" $R/data/openqiarad; chmod 755 $R/data/openqiarad
for c in fbxbusctl fbxupstartctl reboot; do printf '#!/bin/sh\necho "%s $*" >> /tmp/appels\n' $c > $R/usr/bin/$c; chmod 755 $R/usr/bin/$c; done
echo "127.0.0.1 localhost github.com" > $R/etc/hosts
cat > $R/data/openqiara.json <<'J'
{"mqtt":{"broker":""},"web":{"enabled":true},"alarm":{"mode":"standalone","arming_delay_seconds":1,"pending_delay_seconds":7},"video":{"codec":"h265","bitrate":2500000,"gop_denum":1},"rtsp":{"enabled":true},
"sensors":[{"id":1,"type":"DWS","model":"","label":"Porte","radio":{"addr":1,"uid":"a1","system_index":3}},{"id":2,"type":"PIR","model":"","label":"Salon","instant":true,"radio":{"addr":2,"uid":"a2","system_index":0}},
{"id":3,"type":"SRN","model":"","radio":{"addr":3,"uid":"a3","system_index":1}},{"id":4,"type":"KPD","model":"","kpd_codes":[{"password":"0000"}],"radio":{"addr":4,"uid":"a4","system_index":2}}]}
J
# reglages du surveillant : delais d'essai raccourcis, ni Wi-Fi, ni redemarrage, ni hlcamd dans ce banc
mkdir -p $R/data/qp; printf 'TICK=2\nSLOW_SEC=10\nPROMOTE_AFTER=20\nENABLE_WIFI_ACTIONS=0\nENABLE_REBOOT=0\nVIDEO_GONE_SEC=0\nGATEWAY=127.0.0.1\n' > $R/data/qp/guard.conf
ip link set lo multicast on
base64 -d < "$BANC_ICI/../../openqiara/internal/camera/fakehlcamd/testdata/h265-testsrc.b64" > /tmp/h265.bin
mkfifo /tmp/cmd; "$BANC_S/bancmcu" < /tmp/cmd > /tmp/mcu.log 2>&1 & exec 9> /tmp/cmd
"$P/feedhlcamd" -codec h265 -file /tmp/h265.bin 2>/dev/null &
python3 -I - "$P" > /tmp/web.log 2>&1 <<'PY' &
import http.server, ssl, sys
P = sys.argv[1]
class H(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a): super().__init__(*a, directory=P + '/web')
    def translate_path(self, p):
        d = '/Vins069/qiara-openqiara/releases/latest/download/'
        return super().translate_path(p[len(d) - 1:] if p.startswith(d) else '/absent')
s = http.server.ThreadingHTTPServer(('127.0.0.1', 443), H)
c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); c.load_cert_chain(P + '/web.pem', P + '/web.key')
s.socket = c.wrap_socket(s.socket, server_side=True); s.serve_forever()
PY
# la boucle de boot.sh
( while :; do chroot $R /data/openqiarad -web :80 -log /data/openqiarad.log > /tmp/sortie.log 2>&1; sleep 2; done ) &

api() { curl -s --noproxy '*' -m 10 "$@"; }
attend() { local i; for ((i = 0; i < $1 * 2; i++)); do eval "$2" && return 0; sleep 0.5; done; return 1; }     # attend <secondes> <condition>
journal() { cat $R/data/openqiarad.log 2>/dev/null; }
alarme() { api $A/api/v1/alarm | python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("state"))' 2>/dev/null; }
signee() { python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2]))' $R/data/qp/sigupdate.json "$1" 2>/dev/null; }
sante() { sed -n "s/^$1=//p" $R/tmp/qp/health 2>/dev/null; }
emplacement() { run "sha256sum /media/qp/slots/$1/openqiarad" 2>/dev/null | cut -d' ' -f1; }
garde() { # garde <avant> : ce que disait la configuration d'avant est toujours dit ; les cles en plus sont montrees
  python3 -I - "$1" $R/data/openqiara.json <<'PY'
import json, sys
a, b = (json.load(open(f)) for f in sys.argv[1:])
def voir(x, y, ou=''):
    if isinstance(x, dict) and isinstance(y, dict):
        for k in y.keys() - x.keys(): print(f'         en plus : {ou}{k} = {json.dumps(y[k])[:80]}')
        return all([k in y and voir(x[k], y[k], f'{ou}{k}.') for k in x])
    if isinstance(x, list) and isinstance(y, list): return len(x) == len(y) and all([voir(i, j, ou + '[].') for i, j in zip(x, y)])
    if x != y: print(f'         change : {ou[:-1]} : {json.dumps(x)[:80]} -> {json.dumps(y)[:80]}')
    return x == y
sys.exit(not voir(a, b))
PY
}
fin() { # tout le journal utile si un controle a echoue, puis le total
  [ "$fail" = 0 ] || { journal | grep -v 'dropbear 22 absent\|fbxbus: session' | tail -n 60 | cut -c1-260; cat $R/data/qp/sigupdate.json; run "sh /data/qp/qp-update status"; tail -n 5 /tmp/web.log /tmp/sortie.log; }
  summary; exit
}
vital() { local avant=$fail; bon "$@"; [ "$fail" = "$avant" ] || fin; }        # sans lui, la suite n'a plus de sens
images() { # images : 6 s de RTSP ; chaque image H.265 est celle de la source, dans l'ordre, sans trou, avec les memes parametres
  PYTHONDONTWRITEBYTECODE=1 PYTHONPATH=$BANC_ICI/../banc-demon python3 - <<'PY'
import sys, banc
from banc import genre, image, unites
banc.MAISON = '127.0.0.1'
source = unites(open('/tmp/h265.bin', 'rb').read()); images = [u for u in source if image(u)]
servi, recu = banc.rtsp('127.0.0.1', secondes=6); r = [u for u in recu if image(u)]
d = images.index(r[0]) if r and r[0] in images else -1
print(f'         {len(r)} images recues')
sys.exit(not (servi and len(r) >= 120 and d >= 0 and all(u == images[(d + i) % len(images)] for i, u in enumerate(r))
              and {u for u in recu if 32 <= genre(u) <= 34} == {u for u in source if 32 <= genre(u) <= 34}))
PY
}
H19=$(sha256sum < "$P/programme-v19" | cut -d' ' -f1); H20=$(sha256sum < "$P/web/openqiarad-claude-v20" | cut -d' ' -f1)

echo "P1 : la V19 en service, sous QIARA Plus"
vital "la V19 demarre" 'attend 60 "alarme | grep -q disarmed"'
cp $QP_DIST/qp-setup.sh $R/tmp/; QP_TEST=1 QP_VERIFY_STABLE=5 run "sh /tmp/qp-setup.sh install --yes" > /tmp/setup.log 2>&1
vital "QIARA Plus s'installe" 'grep -q "installation reussie" /tmp/setup.log'
bon "la V19 tourne dans l'emplacement good" 'attend 60 "sante version | grep -q claude-v19" && [ "$(emplacement good)" = $H19 ]'
bon "un reglage fait par la page est pris (delai d'entree 9 s)" 'api -XPUT -d "{\"mode\":\"standalone\",\"pending_delay_seconds\":9}" $A/api/v1/config/alarm -o /dev/null -w "%{http_code}" | grep -q 200'
bon "elle rend les images H.265 a l'identique" images
cp $R/data/openqiara.json /tmp/conf-v19.json

echo "P2 : la V20 signee s'installe seule"
vital "la V20 est telechargee et mise a l'essai" 'attend 90 "sante version | grep -q claude-v20"'
bon "flux H.265 constate avec la V20" 'attend 60 "journal | grep -q \"flux vidéo constaté avec la nouvelle version\""'
bon "la V20 rend les images H.265 a l'identique" images
vital "QIARA Plus la valide" 'attend 90 "[ \"\$(emplacement good)\" = $H20 ]"'
bon "la V19 est gardee pour le retour" '[ "$(emplacement prev)" = $H19 ]'
bon "reglages de la V19 tous gardes par la V20" 'garde /tmp/conf-v19.json'

echo "P3 : coupure de courant, alarme armee"
bon "la V20 s'arme et l'ecrit" 'api -XPOST -d "{\"action\":\"arm_away\"}" $A/api/v1/commands/alarm | grep -q "\"ok\":true" && attend 10 "alarme | grep -q armed_away"'
p=$(cat $R/data/qp/state/child); kill -9 "$p"
bon "relancee, la V20 est toujours armee" 'attend 60 "[ \"\$(cat $R/data/qp/state/child)\" != $p ] && alarme | grep -q armed_away"'
# l'essai fini, c'est la verification suivante ou la relance qui l'ecrit
bon "la mise a jour signee se dit installee, numero 2" 'attend 20 "[ \"\$(signee installed_seq)\" = 2 ]" && journal | grep -q "résultat=installee"'
bon "un reglage fait par la page de la V20 est pris (delai d'entree 11 s)" 'api -XPUT -d "{\"mode\":\"standalone\",\"pending_delay_seconds\":11}" $A/api/v1/config/alarm -o /dev/null -w "%{http_code}" | grep -q 200'
cp $R/data/openqiara.json /tmp/conf-v20.json

echo "P4 : retour a la V19, alarme toujours armee"
sleep 3; mkdir -p $R/tmp/qp/cmd; : > $R/tmp/qp/cmd/use-prev          # ce que fait le bouton de Home Assistant
vital "la V19 repart" 'attend 60 "sante version | grep -q claude-v19"'
bon "elle relit l'alarme ecrite par la V20 : armee" 'attend 20 "alarme | grep -q armed_away"'
bon "elle relit les reglages ecrits par la V20" 'garde /tmp/conf-v20.json && grep -q "\"pending_delay_seconds\": *11" $R/data/openqiara.json'
echo "pir 0" >&9; bon "mouvement : elle fait sonner la sirene" 'attend 10 "grep -q \"vers=3 charge=550505\$\" /tmp/mcu.log"'
bon "elle se desarme" 'api -XPOST -d "{\"action\":\"disarm\"}" $A/api/v1/commands/alarm | grep -q "\"ok\":true" && attend 10 "alarme | grep -q disarmed"'
bon "elle note la V20 quittee et ne la reinstalle pas" 'attend 40 "[ \"\$(signee result)\" = refusee ]" && [ "$(signee failed_seq)" = 2 ] && [ ! -e $R/data/qp/state/trial ] && sante version | grep -q claude-v19'
bon "QIARA Plus : precedente en service, aucun essai, deux versions saines" 'run "sh /data/qp/qp-update status" > /tmp/etat; grep -q "^active=prev" /tmp/etat && grep -q "^trial=0" /tmp/etat && grep "^slot_prev=" /tmp/etat | grep -q "valid=1" && grep "^slot_good=" /tmp/etat | grep -q "valid=1"'
bon "aucune panne au journal, aucun redemarrage demande" '! journal | grep -qE "panic|fatal error|SIG[A-Z]+:" && ! grep -q "^reboot" $R/tmp/appels 2>/dev/null'
fin
