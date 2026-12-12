#!/usr/bin/env bash
# Smoke-test one built cuearr binary before it is published (B10-3).
# Usage: scripts/smoke_binary.sh <path-to-cuearr[.exe]> <expected-version>
# Runs on Linux and on Windows (Git Bash). Needs python3 (or python) to write
# a tiny PCM WAV; nothing else (no shntool, flac or ffmpeg).
set -euo pipefail

BIN="${1:?usage: smoke_binary.sh <binary> <version>}"
WANT="${2:?usage: smoke_binary.sh <binary> <version>}"
PORT="${CUEARR_SMOKE_PORT:-18787}"
WORK="$(mktemp -d)"
SERVE_PID=""
cleanup() {
  if [[ -n "$SERVE_PID" ]]; then kill "$SERVE_PID" 2>/dev/null || true; wait "$SERVE_PID" 2>/dev/null || true; fi
  rm -rf "$WORK"
}
trap cleanup EXIT
step() { printf 'smoke: %s\n' "$*"; }
fail() { printf 'smoke: FAIL: %s\n' "$*" >&2; exit 1; }
PY="$(command -v python3 || command -v python || true)"
[[ -n "$PY" ]] || fail "python3 is required to write the WAV fixture"

step "version"
got="$("$BIN" version)"
[[ "$got" == *"$WANT"* ]] || fail "cuearr version printed '$got', want '$WANT'"

step "--help of check, support-bundle, healthcheck"
"$BIN" check --help >/dev/null 2>&1 || fail "check --help"
"$BIN" support-bundle --help >/dev/null 2>&1 || fail "support-bundle --help"
# healthcheck --help prints usage and exits 1 (flag.ErrHelp); require the usage text.
hc_help="$("$BIN" healthcheck --help 2>&1 || true)"
[[ "$hc_help" == *"-url"* ]] || fail "healthcheck --help printed no usage"

step "check on a generated fixture (exit 0)"
mkdir -p "$WORK/album" "$WORK/broken"
"$PY" - "$WORK/album/album.wav" <<'PY'
import struct, sys
rate, ch, bits, seconds = 44100, 2, 16, 6
data = b"\x00" * (rate * ch * bits // 8 * seconds)
with open(sys.argv[1], "wb") as f:
    f.write(b"RIFF" + struct.pack("<I", 36 + len(data)) + b"WAVE")
    f.write(b"fmt " + struct.pack("<IHHIIHH", 16, 1, ch, rate, rate * ch * bits // 8, ch * bits // 8, bits))
    f.write(b"data" + struct.pack("<I", len(data)) + data)
PY
cat >"$WORK/album/album.cue" <<'EOF'
PERFORMER "Smoke Test"
TITLE "Smoke Album"
FILE "album.wav" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two"
    INDEX 01 00:03:00
EOF
"$BIN" check "$WORK/album" >"$WORK/check.txt" 2>&1 || { cat "$WORK/check.txt"; fail "check on a valid album did not exit 0"; }

step "check on a broken sheet (exit 1)"
cp "$WORK/album/album.wav" "$WORK/broken/album.wav"
printf 'FILE "album.wav" WAVE\n  TRACK xx AUDIO\n    INDEX 01 00:00:00\n' >"$WORK/broken/album.cue"
set +e
"$BIN" check "$WORK/broken" >/dev/null 2>&1
rc=$?
set -e
[[ $rc -eq 1 ]] || fail "check on a broken sheet exited $rc, want 1"

step "serve + healthcheck"
mkdir -p "$WORK/data" "$WORK/watch" "$WORK/out"
# Settings come from the environment; the YAML file only has to exist.
printf 'log_level: error\n' >"$WORK/cuearr.yaml"
CUEARR_DATA_DIR="$WORK/data" CUEARR_WATCH_DIRS="$WORK/watch" CUEARR_OUT_DIR="$WORK/out" \
  CUEARR_HTTP_ADDR="127.0.0.1:${PORT}" CUEARR_LOG_LEVEL=error \
  "$BIN" serve --config "$WORK/cuearr.yaml" >"$WORK/serve.log" 2>&1 &
SERVE_PID=$!
ok=0
for _ in $(seq 1 30); do
  if "$BIN" healthcheck --url "http://127.0.0.1:${PORT}/api/v1/health" --timeout 2s >/dev/null 2>&1; then ok=1; break; fi
  sleep 1
done
[[ $ok -eq 1 ]] || { tail -n 40 "$WORK/serve.log" >&2 || true; fail "healthcheck never passed"; }
kill "$SERVE_PID" 2>/dev/null || true
wait "$SERVE_PID" 2>/dev/null || true
SERVE_PID=""

step "support-bundle on that database"
db="$(find "$WORK/data" -maxdepth 1 -name '*.db' | head -n 1)"
[[ -n "$db" ]] || fail "serve created no SQLite database in $WORK/data"
"$BIN" support-bundle --db "$db" --out "$WORK/bundle.tar.gz" >/dev/null 2>&1 || fail "support-bundle exited non-zero"
mkdir -p "$WORK/bundle"
tar -m -xzf "$WORK/bundle.tar.gz" -C "$WORK/bundle" || fail "bundle is not a tar.gz"
summary="$(find "$WORK/bundle" -name summary.json | head -n 1)"
[[ -n "$summary" ]] || fail "bundle has no summary.json"
grep -q "$WANT" "$summary" || fail "summary.json does not name version $WANT"

step "OK ($WANT)"
