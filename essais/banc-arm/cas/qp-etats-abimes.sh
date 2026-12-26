#!/bin/bash
# Ecritures perdues et numeros de processus repris (S-12, S-13 : prevus en V21, QIARA Plus ne change pas en V20).
. "$BANC_ICI/cas/commun.inc"
APPCOMM=sleep
tuer() { pkill -f 'sleep 30[0-9]'; sleep 1; }
echo "A : coupure de courant entre « trial » et « active » dans qp-update stage"
reset; mk good 'exec sleep 300'; mk factory 'exec sleep 301'; mkdir -p $T/qp/state
fake_elf $T/n.bin 1500000; upd stage /tmp/qptest/n.bin > /dev/null
echo good > $T/qp/state/active      # l'ecriture de « active » n'a pas atteint la carte
launch > /dev/null 2>&1 & sleep 4
bon "la bonne version est lancee" '[ "$(cat $T/qp/state/running_slot)" = good ]'
ONCE=2 guard > /dev/null 2>&1; tuer
BID=autre launch > /dev/null 2>&1 & sleep 4
defaut S-12 "apres un autre demarrage, l'essai orphelin est retire (sinon plus aucune mise a jour signee)" '[ ! -e $T/qp/state/trial ]'; tuer
echo "B : le verrou du lanceur porte le numero d'un autre programme"
reset; mk good 'exec sleep 300'; mkdir -p $T/qp/state $T/run/launch.lock; sleep 600 & echo $! > $T/run/launch.lock/pid
launch > /dev/null 2>&1 & sleep 12
defaut S-13 "le lanceur lance quand meme l'application" '[ -e $T/qp/state/running_slot ]'; tuer
echo "C : meme chose pour le surveillant"
mkdir -p $T/run/guard.lock; cp $T/run/launch.lock/pid $T/run/guard.lock/pid; guard > /dev/null 2>&1
defaut S-13 "le surveillant travaille quand meme" '[ -e $T/run/guard-status ]'
echo "D : coupure pendant promote, « good » a perdu son empreinte"
reset; mk good 'exec sleep 300'; mk prev 'exec sleep 301'; mk factory 'exec sleep 302'; mkdir -p $T/qp/state; echo good > $T/qp/state/active
rm $T/bulk/slots/good/openqiarad.sha256; launch > /dev/null 2>&1 & sleep 5
bon "la version precedente est lancee ($(cat $T/qp/state/running_slot 2>/dev/null))" '[ "$(cat $T/qp/state/running_slot)" = prev ]'; tuer
summary
