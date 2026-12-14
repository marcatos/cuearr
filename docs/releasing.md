# Releasing Cuearr

GitHub Releases are produced by pushing an annotated tag matching `v*` (see `.github/workflows/release.yml`). Merging to `main` alone does **not** publish binaries or GHCR images.

## Agents / maintainers

Follow `.cursor/rules/releases.mdc`: after a roadmap batch or other shippable work reaches `main`, cut the next semver tag and push it. Default bump after a batch is **MINOR**. Personal-project identity: push and tag as `marcatos` (`gh auth switch --user marcatos`).

## 1. Pre-release checks (local, on the exact commit you will tag)

Tools: Go (version from `go.mod`), `shntool flac metaflac ffmpeg wavpack wvtag` (Debian: `apt-get install shntool flac ffmpeg wavpack`), Node 20+ for the web tests, `govulncheck` (`go install golang.org/x/vuln/cmd/govulncheck@latest`).

```bash
git checkout main && git pull && git fetch --tags origin
git status --short                       # must be empty

gofmt -l .                               # must print nothing
go vet ./... && go vet -tags corpus ./...
~/go/bin/govulncheck ./...               # must report no vulnerabilities
bash scripts/check_go_version.sh         # go.mod / Dockerfile / workflows agree, FROM lines digest-pinned

# Full suite with the real audio tools required (no silent skips).
bash scripts/generate_fixture.sh testdata/e2e_album_wav wav
CUEARR_REQUIRE_SHNTOOL=1 go test -count=1 ./...
git clean -fdx testdata/e2e_album_wav && git checkout testdata/e2e_album_wav/.gitkeep

# Declared corpus: 100% expected, 0 false completed; refresh the committed report.
CUEARR_CORPUS_REPORT="$PWD/docs/corpus-report.md" go test -count=1 -tags corpus ./internal/corpus
git diff --exit-code docs/corpus-report.md   # CI fails on a stale report

node --test web/app.test.js
go test ./deploy/unraid                  # Unraid CA template + ca_profile.xml checks
```

The corpus gate (`internal/corpus`) fails on any false `completed`, on an `expect: completed` pass rate under 95%, or on fewer than 50 cases. A release candidate should be at 100%.

## 2. Smoke-test a local binary

`scripts/smoke_binary.sh` is the same script the `release` workflow runs on every native runner. It needs only `python3` (to write a tiny WAV):

```bash
VERSION=v0.X.Y
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w -X main.version=$VERSION" -o /tmp/cuearr-smoke ./cmd/cuearr
bash scripts/smoke_binary.sh /tmp/cuearr-smoke "$VERSION"
rm -f /tmp/cuearr-smoke
```

It checks `cuearr version` prints the tag, `--help` of `check`/`support-bundle`/`healthcheck`, `cuearr check` exit `0` on a generated album and `1` on a broken sheet, `cuearr serve` on a temp data dir with `cuearr healthcheck` passing, and `cuearr support-bundle` exit `0` with no secret in the archive. Use the same `-ldflags` as `release.yml` if they change.

## 3. Optional: short soak

`scripts/soak.sh` with no argument is the ~10 s fast mode CI runs; `scripts/soak.sh 2m /tmp/cuearr-soak` gives a quick longevity signal and writes `soak-reports/soak-<UTC>.md` (jobs, false completed, goroutine / fd / heap / RSS drift). A `v1.*` tag needs the 7-day run (see below and [soak.md](soak.md)). Do not commit ad-hoc soak reports.

## 4. CHANGELOG and docs

- Move the `[Unreleased]` entries of `CHANGELOG.md` under `## [0.X.Y] - YYYY-MM-DD`.
- Update `docs/roadmap-batches.md` (batch status) and any README section the release changes.
- Commit on `main` (`docs(release): v0.X.Y`) and push; wait for `ci` (unit, e2e, corpus, govulncheck, docker-smoke) to be green on that commit.

## 5. Tag and publish

```bash
gh auth switch --user marcatos
git tag -a v0.X.Y -m "v0.X.Y — summary"
git push origin v0.X.Y
gh run watch "$(gh run list --workflow release --limit 1 --json databaseId -q '.[0].databaseId')"
```

What `release.yml` does, in order:

1. **binaries** — cross-compiles linux amd64/arm64, darwin amd64/arm64 and windows amd64 and attests each archive with `actions/attest-build-provenance` (Sigstore-signed SLSA provenance).
2. **smoke** — downloads each linux-amd64, linux-arm64 (`ubuntu-24.04-arm`) and windows-amd64 (Git Bash) binary on a native runner and runs `scripts/smoke_binary.sh <bin> <tag>`. Darwin is built and attested but not smoke-tested yet. A failing smoke job blocks publishing. Pull requests that touch `release.yml`, `scripts/smoke_binary.sh`, `cmd/**` or `go.mod` run build + smoke only (no attestation, release or image).
3. **release** (`needs: [binaries, smoke]`, tags only) — creates the GitHub Release with the binary archives and generated release notes.
4. **docker** (tags only, runs in parallel with the jobs above, so a red smoke job leaves an image without a Release: delete that image tag before fixing forward) — builds and pushes the multi-arch image (`linux/amd64,linux/arm64`) to `ghcr.io/marcatos/cuearr:v0.X.Y` and `:latest` with BuildKit `sbom: true` (SPDX SBOM) and `provenance: mode=max` attestations in the image index, plus a GitHub artifact attestation for the image digest.

## 6. Post-release verification

```bash
# Multi-arch manifest
docker buildx imagetools inspect ghcr.io/marcatos/cuearr:v0.X.Y   # lists linux/amd64 and linux/arm64

# SBOM + SLSA provenance stored next to the image
docker buildx imagetools inspect ghcr.io/marcatos/cuearr:v0.X.Y --format '{{ json .SBOM }}' | head -c 400
docker buildx imagetools inspect ghcr.io/marcatos/cuearr:v0.X.Y --format '{{ json .Provenance }}' | head -c 400

# GitHub artifact attestations (signed by this repo's release workflow)
gh attestation verify oci://ghcr.io/marcatos/cuearr:v0.X.Y --repo marcatos/cuearr
gh release download v0.X.Y --repo marcatos/cuearr --pattern 'cuearr-v0.X.Y-linux-amd64.tar.gz'
gh attestation verify cuearr-v0.X.Y-linux-amd64.tar.gz --repo marcatos/cuearr

# The image runs the way Unraid runs it
docker run --rm --user 99:100 ghcr.io/marcatos/cuearr:v0.X.Y version
```

**Unraid Community Applications template:** `deploy/unraid/cuearr.xml` points at `ghcr.io/marcatos/cuearr:latest`, so a release needs no template edit unless config, ports, paths or `CUEARR_*` variables changed. When they did: update the template and `ca_profile.xml`, run `go test ./deploy/unraid` (CA fields, https URLs, PNG icon, `--user 99:100`, not privileged, known variables, masked secrets), add a `<Changes>` entry, and follow [unraid-ca-submission.md](unraid-ca-submission.md). The `docker-smoke` workflow runs the image the way the template does.

If anything fails after the tag is public, do not move or delete the tag: fix forward with the next patch release.

## v1.* gate

Before any `v1.*` tag (#39):

- [ ] CI green on the release commit, including `TestUpgradeMatrix`, `TestSchemaFixturesCoverEveryRelease` and `TestCuearrRestoreUpgradesEveryReleasedSchema`. If the release changes the schema, add `testdata/schemas/schema-vN.sql` and its row in `schemaFixtures`; add the new version to that table either way.
- [ ] A 7-day soak of the candidate image recorded in `docs/soak-<date>.md` ([procedure](soak.md)): zero false `completed`, zero damaged originals, zero jobs stuck `running`/`publishing` after restarts, `scripts/soak.sh 168h` gate PASS.
- [ ] No change breaks the [compatibility contract](compatibility.md) without a deprecation already two minors old.

## Toolchain and base images

- The `go` directive in `go.mod` is the only place the Go version lives. `ci.yml` and `release.yml` use `actions/setup-go` with `go-version-file: go.mod`; the Dockerfile build stage uses the matching `golang:<version>-trixie` tag. `scripts/check_go_version.sh` (CI job `govulncheck`) fails when they drift or when a `FROM` line is not digest-pinned.
- Both bases (`golang:*-trixie`, `debian:trixie-slim`) are pinned to their multi-arch index digest, so `linux/amd64` and `linux/arm64` builds keep working. Dependabot (`.github/dependabot.yml`) opens weekly PRs for Go modules, GitHub Actions and the Docker bases.
- `govulncheck ./...` runs on every push and pull request and must be clean.
