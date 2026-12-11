#!/usr/bin/env bash
# go.mod is the single source of the Go version. CI and release read it with
# actions/setup-go go-version-file; the Docker build stage must use the same tag.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mod="$(awk '$1 == "go" { print $2; exit }' "$ROOT/go.mod")"
docker="$(sed -n 's/^FROM golang:\([0-9][0-9.]*\)-.*/\1/p' "$ROOT/deploy/docker/Dockerfile" | head -n1)"
echo "go.mod go=${mod} Dockerfile golang=${docker}"
if [[ -z "$mod" || "$mod" != "$docker" ]]; then
  echo "Go version mismatch: go.mod has ${mod:-none}, deploy/docker/Dockerfile has ${docker:-none}" >&2
  exit 1
fi
if grep -REn 'go-version: ' "$ROOT/.github/workflows"; then
  echo "workflows must use go-version-file: go.mod, not a literal go-version" >&2
  exit 1
fi
while read -r ref; do
  [[ "$ref" == *@sha256:* ]] || { echo "base image not digest-pinned: $ref" >&2; exit 1; }
done < <(awk '$1 == "FROM" { print $2 }' "$ROOT/deploy/docker/Dockerfile")
echo "ok"
