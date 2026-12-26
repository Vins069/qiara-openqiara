#!/bin/sh
# Builds openqiarad for the camera (ARMv7 hard-float, CGO through zig cc) with a reproducible checksum:
# -buildvcs=false (otherwise Go stamps the git state into the binary and the checksum changes with every
# commit or dirty tree), -trimpath, and a date passed in rather than read from the clock.
#   sh scripts/build-arm.sh v16 2026-11-01 [output] [seq]   (output relative to the current directory,
#                                                       default ./openqiarad-claude-<version>; seq: number of the
#                                                       signed update this binary is, the "seq" of its update.json,
#                                                       0 = unsigned build, see docs/mise-a-jour-signee.md)
# The version string is v0.1.0-rc.23-claude-<version>: OpenQIARA Claude V16 is built on the
# OpenQiara v0.1.0-rc.23 release; the « -claude » suffix blocks web UI and automatic updates
# (handlers_update.go, main.go), which would replace the distribution by a published release.
# Requires the Go of the go.mod toolchain line (downloaded if absent) and zig 0.17.0 (pip install ziglang==0.17.0).
# Both are checked: another version gives another checksum. OQ_TOOLCHAIN_LIBRE=1 skips the check (development builds
# only, never a delivery).
# Same checksum on any machine, wherever the sources and zig are installed (essais/construction/matrice.sh proves it):
#   - no build ID (-buildid=, --build-id=none), no symbol nor debug section from the C objects (--strip-all): they
#     carry the paths of the sources and of zig;
#   - empty Go and zig caches at each build: a cached object may come from another directory or another recipe;
#   - the caller's Go and C settings (go env -w, a go.work in a parent directory, GOFLAGS, CGO_CFLAGS...) are
#     ignored, they would change the binary.
set -e
TAG=${1:?version (e.g. v16)}; DATE=${2:?date (YYYY-MM-DD)}; OUT=${3:-openqiarad-claude-$TAG}; SEQ=${4:-0}
case "$SEQ" in ''|*[!0-9]*) echo "seq : entier positif attendu" >&2; exit 1;; esac
case "$OUT" in /*) ;; *) OUT=$(pwd)/$OUT;; esac
cd "$(dirname "$0")/.."
GOVOULU=$(awk '$1 == "toolchain" {print $2}' go.mod)
[ -n "$GOVOULU" ] || { echo "ligne toolchain absente de go.mod" >&2; exit 1; }
export GOTOOLCHAIN="${GOTOOLCHAIN:-$GOVOULU}" GOENV=off GOWORK=off
unset GO_EXTLINK_ENABLED GOFLAGS GOEXPERIMENT GODEBUG GOFIPS140 CGO_CFLAGS CGO_CPPFLAGS CGO_CXXFLAGS CGO_LDFLAGS
if [ "${OQ_TOOLCHAIN_LIBRE:-0}" != 1 ]; then
  GOV=$(go env GOVERSION)
  [ "$GOV" = "$GOVOULU" ] || { echo "$GOVOULU attendu (go.mod), trouvé : $GOV (sans GOTOOLCHAIN, il est téléchargé)" >&2; exit 1; }
  ZV=$(python3 -m ziglang version 2>/dev/null || true)
  [ "$ZV" = 0.17.0 ] || { echo "zig 0.17.0 attendu, trouvé : ${ZV:-absent} (pip install ziglang==0.17.0)" >&2; exit 1; }
fi
W=$(mktemp -d "${TMPDIR:-/tmp}/build-arm.XXXXXX"); trap 'rm -rf "${W:?}"' EXIT; trap 'exit 1' HUP INT TERM
export GOTMPDIR="$W" GOCACHE="$W/go" ZIG_GLOBAL_CACHE_DIR="$W/zig-global" ZIG_LOCAL_CACHE_DIR="$W/zig-local"
printf '#!/bin/sh\nexec python3 -m ziglang cc -target arm-linux-gnueabihf.2.30 "$@"\n' > "$W/zigcc"; chmod +x "$W/zigcc"
CGO_ENABLED=1 CC="$W/zigcc" GOOS=linux GOARCH=arm GOARM=7 \
  go build -buildvcs=false -trimpath -ldflags "-s -w -buildid= '-extldflags=-Wl,--strip-all -Wl,--build-id=none' -X main.version=v0.1.0-rc.23-claude-$TAG -X main.commit=claude-$TAG -X main.date=$DATE -X 'main.signedSeq=OQSEQ=$SEQ;'" -o "$OUT" ./cmd/openqiarad
echo "$(sha256sum "$OUT")  ($(stat -c %s "$OUT") bytes, Go $(go version | cut -d' ' -f3), zig $(python3 -m ziglang version))"
