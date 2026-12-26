#!/usr/bin/env bash
# memoire.sh : le meme code construit avec deux versions de Go prend-il la meme memoire ? (constat X-16, plan § lot 8)
#   bash essais/construction/memoire.sh go1.26.12 go1.27.5 [repetitions]      environ 2 min, 5 repetitions
# Le vrai programme tourne dans le banc du demon (courtier, capteurs, flux H.265), avec les reglages memoire poses par
# QIARA Plus sur la camera (GOGC=75, GOMEMLIMIT=32MiB). Trois constructions, sans code C :
#   386    32 bits comme la camera, executee sans emulateur : la memoire totale y est mesurable ;
#   amd64  idem en 64 bits ;   arm  par qemu : seule la memoire comptee par Go y a un sens.
# « reservee par Go » : adresses obtenues du systeme, occupees ou non. « occupee » : ce que la machine a vraiment donne.
# Au repos : moyenne des secondes 40 a 60. En lecture : moyenne sur 10 s, un lecteur RTSP branche.
# Il faut ce qu'il faut a essais/banc-demon (root, ou « unshare -r »), et qemu-arm-static. Rien n'est ecrit dans le depot.
set -u
A=${1:?premiere version de Go, par exemple go1.26.12}; B=${2:?seconde version de Go}; N=${3:-5}
DEPOT=$(cd "$(dirname "$0")/../.." && pwd); W=$(mktemp -d "${TMPDIR:-/var/tmp}/memoire.XXXXXX"); trap 'rm -rf "${W:?}"' EXIT
mkdir -p "$W/essais" "$W/sorties"; cp -r "$DEPOT/essais/banc-demon" "$W/essais/"; ln -s "$DEPOT/openqiara" "$W/openqiara"
for g in "$A" "$B"; do for a in 386 amd64 arm; do
  ( cd "$DEPOT/openqiara" && GOTOOLCHAIN=$g CGO_ENABLED=0 GOARCH=$a GOARM=7 go build -buildvcs=false -trimpath -ldflags "-s -w -X main.version=banc-claude" -o "$W/$g-$a" ./cmd/openqiarad ) || exit 2
done; done
# le programme ARM passe par qemu, que la racine privee du banc voit dans /usr
sed -i 's|^chmod 755 "$W/banc/"\*|cp "$PROGRAMME_ARM" "$W/banc/arm"; &|' "$W/essais/banc-demon/banc-demon.sh"
grep -q PROGRAMME_ARM "$W/essais/banc-demon/banc-demon.sh" || { echo "banc-demon.sh a change : memoire.sh est a revoir"; exit 2; }
printf '#!/bin/sh\nexec qemu-arm-static /banc/arm "$@"\n' > "$W/par-qemu"
cat > "$W/essais/banc-demon/cas/memoire.py" <<'PY'
from banc import *
os.environ.update(GOGC="75", GOMEMLIMIT="32MiB")
os.makedirs("/data/qp"); open("/data/qp/qp-guard", "w").close()      # QIARA Plus present : la sante est ecrite
h, c, m = Hlcamd(), Courtier(), Mcu()
d = Demon(courtier=c, mcu=m, config={"rtsp": {"enabled": True}}); t0 = time.time(); d.pret()
def releve(duree):
    r, fin_ = [], time.time() + duree
    while time.time() < fin_:
        s = dict(l.split(":", 1) for l in open(f"/proc/{d.p.pid}/status") if ":" in l)
        k = dict(l.strip().split("=", 1) for l in open("/tmp/qp/health") if "=" in l)
        r.append([int(s["VmRSS"].split()[0]), int(s["RssAnon"].split()[0]), int(s["VmRSS"].split()[0]) - int(s["RssAnon"].split()[0])] + [int(k["go_total_kb"]), int(k["go_heap_kb"]), int(k["goroutines"])]); time.sleep(1)
    return [round(sum(x) / len(r)) for x in zip(*r)]
time.sleep(max(0, 40 - (time.time() - t0)))
print("MEM repos", *releve(20))
t = threading.Thread(target=lambda: rtsp(secondes=16), daemon=True); t.start(); time.sleep(5)
print("MEM lecture", *releve(10)); bon("mesure faite", True); fin()
PY
R=(); [ "$(id -u)" = 0 ] || R=(unshare -r)
for ((i = 1; i <= N; i++)); do for g in "$A" "$B"; do for a in 386 amd64 arm; do
  p=$W/$g-$a; [ $a != arm ] || p=$W/par-qemu
  # shellcheck disable=SC2024
  PROGRAMME_ARM=$W/$g-arm OPENQIARAD=$p BANC_SORTIES=$W/sorties/$g-$a-$i "${R[@]}" bash "$W/essais/banc-demon/banc-demon.sh" memoire > "$W/sorties/$g-$a-$i.txt" 2>&1 &
done; done; done; wait
python3 -I - "$W" "$A" "$B" "$N" <<'PY'
import glob, statistics as st, sys
W, A, B, N = sys.argv[1:]; manque = 0
print(f"{N} repetitions ; moyenne (plus petit - plus grand), en Kio")
for a in ("386", "amd64", "arm"):
    for q in ("repos", "lecture"):
        v = {}
        for g in (A, B):
            l = [[int(x) for x in s.split()[2:]] for f in glob.glob(f"{W}/sorties/{g}-{a}-*/memoire.txt") for s in open(f, errors="replace") if s.startswith(f"MEM {q} ")]
            manque += int(N) - len(l); v[g] = list(zip(*l))
        if not (v[A] and v[B]): continue
        for i, nom in enumerate(("memoire occupee", "  donnees", "  pages du programme", "reservee par Go", "  objets Go", "taches Go")):
            if a == "arm" and i < 3: continue
            x, y = v[A][i], v[B][i]
            print(f"{a:6}{q:8} {nom:22} {A} {st.mean(x):8.0f} ({min(x)}-{max(x)})   {B} {st.mean(y):8.0f} ({min(y)}-{max(y)})   ecart {st.mean(y) - st.mean(x):+7.0f}  {100 * (st.mean(y) / st.mean(x) - 1):+5.1f} %")
print(f"=== {manque} mesure(s) manquante(s) ==="); sys.exit(manque > 0)
PY
r=$?; [ $r = 0 ] || tail -n 15 "$W/sorties/$A-386-1.txt"; exit $r
