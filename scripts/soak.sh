#!/usr/bin/env bash
# Longevity soak for the v1.0 gate (#39). See docs/soak.md.
#
#   scripts/soak.sh            # fast mode (~10 s): the same run CI does
#   scripts/soak.sh 168h       # the 7-day v1.0 soak
#   scripts/soak.sh 30m /srv/soak
#
# Writes soak-reports/soak-<UTC timestamp>.md and exits non-zero when the gate
# fails (false completed, damaged original, stuck job, failed album, or
# goroutine / fd / heap drift).
set -euo pipefail

duration="${1:-}"
workdir="${2:-}"
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

for tool in go shntool flac metaflac ffmpeg; do
  command -v "$tool" >/dev/null || { echo "soak: $tool not found in PATH" >&2; exit 2; }
done

mkdir -p soak-reports
report="$root/soak-reports/soak-$(date -u +%Y%m%dT%H%M%SZ).md"
export CUEARR_REQUIRE_SHNTOOL=1
export CUEARR_SOAK_REPORT="$report"
if [ -n "$duration" ]; then
  export CUEARR_SOAK_DURATION="$duration"
fi
if [ -n "$workdir" ]; then
  mkdir -p "$workdir"
  export CUEARR_SOAK_DIR="$workdir"
fi

echo "soak: duration=${duration:-fast} report=$report"
status=0
go test -count=1 -timeout 0 -v -run '^TestSoak$' ./internal/soak 2>&1 | grep -E '^(=== RUN|--- |PASS|FAIL|ok|\s+soak)' || status=$?
status=${PIPESTATUS[0]:-$status}
[ -f "$report" ] && cat "$report"
exit "$status"
