#!/usr/bin/env bash
# essais-wifi.sh : controle du nom du Wi-Fi, --diagnostic, --wifi-seul et menage de /media/720p, sur une fausse carte SD (Linux, root, e2fsprogs).
#   sudo bash essais-wifi.sh <dossier du paquet decompresse>
# Les journaux de camera utilises ici sont construits d'apres un journal reel de demarrage reussi ; les cas d'echec sont
# deduits de boot.sh, faute de journal reel d'une camera qui n'a pas trouve son Wi-Fi.
set -u
PK=$(cd "$1" && pwd); ICI=$(cd "$(dirname "$0")" && pwd); W=$(mktemp -d); trap 'rm -rf "$W"' EXIT; cd "$W"
python3 "$ICI/image-carte.py" "$W"
T=0; E=0; SECRET='motdepasse-SECRET1'
bon() { T=$((T+1)); if eval "$2"; then echo "ok    $1"; else E=$((E+1)); echo "ECHEC $1"; sed 's/^/      | /' sortie; fi; }
h() { printf '%s' "$1" | od -An -v -tx1 | tr -d ' \n'; }
conf() { printf 'WIFI_SSID=%s\nWIFI_MOT_DE_PASSE=%s\nCLE_SSH_PUBLIQUE=%s/cle.pub\nMQTT_SERVEUR=192.168.1.10\n' "$1" "${2:-$SECRET}" "$W" > conf.txt; }
lancer() { local rep=$1; shift; printf "$rep" | bash "$PK/preparer-carte-sd.sh" --image carte.img --configuration conf.txt "$@" > sortie 2>&1; RC=$?; cat sortie >> tout; }
dit() { grep -qF -- "$1" sortie; }
p2() { dd if=carte.img of=p2.img bs=1M skip=65 count=20 2>/dev/null; }
lire() { p2; rm -f lu; debugfs -R "dump $1 lu" p2.img >/dev/null 2>&1; cat lu 2>/dev/null; }
poser() { p2; { echo "rm $2"; echo "write $1 $2"; } | debugfs -w p2.img >/dev/null 2>&1; dd if=p2.img of=carte.img bs=1M seek=65 conv=notrunc 2>/dev/null; }
echo "ssh-ed25519 AAAA essai" > cle.pub
{ echo "$(h 'Freebox Dupont') 2437"; echo "$(h 'Freebox Dupont') 5180"; echo "$(h 'Voisin-A1B3') 2412"; echo "$(h 'Que5G') 5500"
  echo "$(h 'Été à la mer') 2462"; echo "$(h "L'Abri_2") 2462"; echo "$(printf 'Mal\033[31mX' | od -An -v -tx1 | tr -d ' \n') 2412"
  echo "zz 2412"; echo " 2412"; echo "0000 2412"; echo "$(h 'abc') 2412"; } > res.txt

echo "== controle du nom (essai a blanc)"
cp vierge.img carte.img; S0=$(sha256sum < carte.img)
nom() { conf "$1"; lancer '' --essai --reseaux res.txt; }
nom 'Freebox Dupont'; bon "nom exact accepte" '[ $RC = 0 ] && dit "capte par cet ordinateur en 2,4 GHz" && ! dit ATTENTION'
nom 'freebox-dupont'; bon "majuscules et tiret signales" 'dit "mais « Freebox Dupont » l"'
nom 'Freebox Dupond'; bon "faute de frappe signalee" 'dit "mais « Freebox Dupont » l"'
nom 'Ete a la mer'; bon "accents signales" 'dit "mais « Été à la mer » l"'
nom 'L’Abri 2'; bon "apostrophe typographique signalee" 'dit "« L'"'"'Abri_2 » l"'
nom 'Que5G'; bon "5 GHz seulement" 'dit "qu'"'"'en 5 GHz"'
nom 'ReseauCache'; bon "reseau absent : liste, sans blocage" '[ $RC = 0 ] && dit "Reseaux captes" && dit "« Voisin-A1B3 »" && ! dit "« Que5G »"'
bon "nom de reseau hostile neutralise" '! LC_ALL=C grep -q "$(printf "\033")" sortie'
nom 'abd'; bon "nom court : pas de proposition hasardeuse" '! dit "l'"'"'est. Le nom"'
nom ' Freebox Dupont'; bon "espace en tete signale" 'dit "commence ou finit par un espace"'
conf 'Freebox Dupont'; lancer '' --essai --reseaux absent.txt; bon "sans liste : non controle, sans blocage" '[ $RC = 0 ] && dit "non controle"'
nom '123456789012345678901234567890123'; bon "nom de 33 octets refuse" '[ $RC != 0 ] && dit "32 octets"'
bon "essai a blanc : carte intacte" '[ "$S0" = "$(sha256sum < carte.img)" ]'

echo "== diagnostic et correction refuses sur une carte jamais preparee"
conf 'Freebox Dupont'; lancer '' --diagnostic; bon "diagnostic refuse" '[ $RC != 0 ] && dit "pas encore ete preparee"'
lancer 'o\n' --wifi-seul; bon "correction refusee" '[ $RC != 0 ] && dit "pas encore ete preparee"'
bon "carte intacte" '[ "$S0" = "$(sha256sum < carte.img)" ]'

echo "== preparation"
conf 'Voisin-A1B2'; lancer '\no\n' --reseaux res.txt; bon "reponse vide : nom garde" '[ $RC = 0 ] && dit "nom garde" && [ "$(lire wifi_ssid)" = "Voisin-A1B2" ]'
cp vierge.img carte.img; conf 'freebox-dupont'; lancer 'n\nn\n' --reseaux res.txt; bon "refus final : rien d'ecrit" '[ $RC != 0 ] && [ "$S0" = "$(sha256sum < carte.img)" ]'
lancer '' --oui --reseaux res.txt; bon "--oui : jamais de nom change seul" '[ $RC = 0 ] && [ "$(lire wifi_ssid)" = freebox-dupont ]'
cp carte.img preparee.img

echo "== diagnostic"
diag() { local s; s=$(sha256sum < carte.img); lancer '' --diagnostic --reseaux res.txt; [ "$s" = "$(sha256sum < carte.img)" ] || { echo "CARTE MODIFIEE" >> sortie; RC=99; }; }
diag; bon "aucun journal : pas demarree" '[ $RC = 0 ] && dit "aucun journal"'
tete='=== boot_wifi 1970-01-12T14:46:41+01:00 ===\nconfigured SSID: freebox-dupont\nSSID bytes: 14  PASS bytes: 18\n'
fin='--- dmesg ssv6x5x tail ---\n[   29.811388] SSV6X5X of iComm-semi\n=== end ===\n'
printf "$tete[+2x2s] ssv0 present\n--- final state ---\noperstate: unknown\n7: ssv0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500\n    link/ether 02:11:22:33:44:55 brd ff:ff:ff:ff:ff:ff\n    inet 192.168.1.50/24 brd 192.168.1.255 scope global ssv0\n$fin" > j; poser j boot_wifi.log
diag; bon "demarrage reussi (operstate unknown, comme sur une vraie camera)" 'dit "le Wi-Fi fonctionnait" && dit "192.168.1.50"'
bon "adresse materielle masquee dans le rapport" '! grep -q "02:11:22" diagnostic-carte-*.txt && grep -q "xx:xx:xx" diagnostic-carte-*.txt'
printf "$tete[+2x2s] ssv0 present\n--- final state ---\noperstate: down\n7: ssv0: <NO-CARRIER,BROADCAST,MULTICAST,UP> mtu 1500\n    link/ether 02:11:22:33:44:55 brd ff:ff:ff:ff:ff:ff\n$fin" > j; poser j boot_wifi.log
diag; bon "Wi-Fi introuvable : causes et nom voisin" 'dit "sans obtenir d'"'"'adresse" && dit "mais « Freebox Dupont » l"'
printf "$tete[+2x2s] ssv0 present\n--- final state ---\n7: ssv0: <UP,LOWER_UP>\n    inet 169.254.3.4/16 scope link ssv0\n$fin" > j; poser j boot_wifi.log
diag; bon "adresse automatique 169.254 : pas une vraie adresse" 'dit "sans obtenir d'"'"'adresse"'
bon "Wi-Fi sans adresse : le message dit la duree observee par le journal (E2-14)" 'dit "deux premieres minutes"'
printf "${tete}FAIL: ssv0 interface never appeared (driver ssv6x5x not loaded?)\n" > j; poser j boot_wifi.log
diag; bon "puce Wi-Fi absente" 'dit "puce Wi-Fi"'
bon "puce Wi-Fi absente : le message dit que le journal n'observe que la premiere minute (E2-14)" 'dit "premiere minute"'
printf "$tete[+2x2s] ssv0 present\n" > j; poser j boot_wifi.log
diag; bon "camera debranchee trop tot" 'dit "debranchee trop tot"'

echo "== correction du Wi-Fi"
AV=$(p2; for f in openqiara.json boot.sh openqiarad fbxhome.xml iv_license ssh_authorized_keys; do debugfs -R "cat $f" p2.img 2>/dev/null | sha256sum; done)
conf 'Freebox Dupont' 'nouveau-SECRET2'; lancer 'n\n' --wifi-seul --reseaux res.txt; bon "refus : rien d'ecrit" '[ $RC != 0 ] && [ "$(lire wifi_ssid)" = freebox-dupont ]'
# journal ext4 non rejoue, comme apres une coupure de courant
p2; debugfs -w -R "feature needs_recovery" p2.img >/dev/null 2>&1; dd if=p2.img of=carte.img bs=1M seek=65 conv=notrunc 2>/dev/null
printf 'WIFI_SSID=Freebox Dupont\nWIFI_MOT_DE_PASSE=nouveau-SECRET2\n' > conf.txt   # ni cle SSH ni MQTT exiges
lancer 'o\n' --wifi-seul --reseaux res.txt; bon "nom et mot de passe remplaces" '[ $RC = 0 ] && [ "$(lire wifi_ssid)" = "Freebox Dupont" ] && [ "$(lire wifi_pass)" = nouveau-SECRET2 ]'
bon "droits : wifi_pass lisible par root seul" 'p2; debugfs -R "stat wifi_pass" p2.img 2>/dev/null | grep -q "Mode:  0600"'
bon "systeme de fichiers sain" 'p2; e2fsck -fn p2.img >/dev/null 2>&1'
bon "tous les autres fichiers identiques" '[ "$AV" = "$(p2; for f in openqiara.json boot.sh openqiarad fbxhome.xml iv_license ssh_authorized_keys; do debugfs -R "cat $f" p2.img 2>/dev/null | sha256sum; done)" ]'
bon "autres partitions intactes" 'cmp -s <(head -c $((65*1048576)) carte.img) <(head -c $((65*1048576)) preparee.img) && cmp -s <(tail -c +$((85*1048576+1)) carte.img) <(tail -c +$((85*1048576+1)) preparee.img)'
# ecriture en panne (faux debugfs qui ignore -w) : la carte doit revenir a son etat de depart
mkdir faux; printf '#!/bin/sh\n[ "$1" = -w ] && { cat >/dev/null; exit 0; }\nexec %s "$@"\n' "$(command -v debugfs)" > faux/debugfs; chmod +x faux/debugfs
cp preparee.img carte.img; S1=$(sha256sum < carte.img); PATH=$W/faux:$PATH lancer 'o\n' --wifi-seul --reseaux res.txt
bon "ecriture en panne : carte remise dans son etat de depart" '[ $RC != 0 ] && dit "etat de depart" && [ "$S1" = "$(sha256sum < carte.img)" ]'

echo "== menage des anciens enregistrements"
p3() { dd if=carte.img of=p3.img bs=1M skip=85 count=400 2>/dev/null; }
choix() { p3; rm -f lu; debugfs -R "dump /oqc/installation.conf lu" p3.img >/dev/null 2>&1; sed -n 's/^MENAGE_720P=//p' lu; }
conf 'Freebox Dupont'
cp vierge.img carte.img; lancer 'o\n' --reseaux res.txt; bon "carte peu occupee : aucune question" '[ $RC = 0 ] && ! dit "anciens enregistrements" && [ "$(choix)" = non ]'
head -c 230000000 /dev/urandom > gros
cp vierge.img pleine.img; dd if=vierge.img of=p3.img bs=1M skip=85 count=400 2>/dev/null; { echo "mkdir 720p"; echo "mkdir 720p/1"; echo "write gros 720p/1/video"; } | debugfs -w p3.img >/dev/null 2>&1; dd if=p3.img of=pleine.img bs=1M seek=85 conv=notrunc 2>/dev/null
video() { p3; debugfs -R "stat /720p/1/video" p3.img 2>/dev/null | grep -q "Size: 230000000"; }
cp pleine.img carte.img; lancer '' --essai --reseaux res.txt; bon "essai a blanc : signale, sans question" '[ $RC = 0 ] && dit "anciens enregistrements" && ! dit DEFINITIVEMENT'
lancer '\no\n' --reseaux res.txt; bon "reponse vide : gardes" '[ $RC = 0 ] && dit DEFINITIVEMENT && [ "$(choix)" = non ] && video'
cp pleine.img carte.img; lancer '' --oui --reseaux res.txt; bon "--oui : gardes" '[ $RC = 0 ] && [ "$(choix)" = non ] && video'
cp pleine.img carte.img; lancer 'o\no\n' --reseaux res.txt; bon "accord : note pour la camera, rien efface par le PC" '[ $RC = 0 ] && [ "$(choix)" = oui ] && video'
rm -f gros p3.img pleine.img

cp tout sortie; bon "aucun mot de passe dans les messages ni les rapports" '! grep -q SECRET tout diagnostic-carte-*.txt'
echo "=== $T essais, $E echec(s) ==="; [ $E = 0 ]
