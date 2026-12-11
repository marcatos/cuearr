# Releasing Cuearr

GitHub Releases are produced by pushing an annotated tag matching `v*` (see `.github/workflows/release.yml`). Merging to `main` alone does **not** publish binaries or GHCR images.

## Agents / maintainers

Follow `.cursor/rules/releases.mdc`: after a roadmap batch or other shippable work reaches `main`, cut the next semver tag and push it. Default bump after a batch is **MINOR**.

## Manual steps

```bash
gh auth switch --user marcatos
git checkout main && git pull && git fetch --tags origin
git tag -a v0.X.Y -m "v0.X.Y — summary"
git push origin v0.X.Y
# watch: Actions → release
```

Images: `ghcr.io/marcatos/cuearr:v0.X.Y` and `:latest`.

## v1.* gate

Before any `v1.*` tag (#39):

- [ ] CI green on the release commit, including `TestUpgradeMatrix`, `TestSchemaFixturesCoverEveryRelease` and `TestCuearrRestoreUpgradesEveryReleasedSchema`. If the release changes the schema, add `testdata/schemas/schema-vN.sql` and its row in `schemaFixtures`; add the new version to that table either way.
- [ ] A 7-day soak of the candidate image recorded in `docs/soak-<date>.md` ([procedure](soak.md)): zero false `completed`, zero damaged originals, zero jobs stuck `running`/`publishing` after restarts, `scripts/soak.sh 168h` gate PASS.
- [ ] No change breaks the [compatibility contract](compatibility.md) without a deprecation already two minors old.

## Toolchain and base images

- The `go` directive in `go.mod` is the only place the Go version lives. `ci.yml` and `release.yml` use `actions/setup-go` with `go-version-file: go.mod`; the Dockerfile build stage uses the matching `golang:<version>-trixie` tag. `scripts/check_go_version.sh` (CI job `govulncheck`) fails when they drift or when a `FROM` line is not digest-pinned.
- Both bases (`golang:*-trixie`, `debian:trixie-slim`) are pinned to their multi-arch index digest, so `linux/amd64` and `linux/arm64` builds keep working. Dependabot (`.github/dependabot.yml`) opens weekly PRs for Go modules, GitHub Actions and the Docker bases.
- `govulncheck ./...` runs on every push and pull request and must be clean.

## Supply chain: SBOM and provenance

Each release image is pushed by `docker/build-push-action` with `sbom: true` and `provenance: mode=max` (BuildKit attestations in the image index), and `actions/attest-build-provenance` adds a Sigstore-signed GitHub artifact attestation for the image digest and for every release binary.

Verify an image:

```bash
# SBOM + SLSA provenance stored next to the image
docker buildx imagetools inspect ghcr.io/marcatos/cuearr:v0.X.Y --format '{{ json .SBOM }}' | head -c 400
docker buildx imagetools inspect ghcr.io/marcatos/cuearr:v0.X.Y --format '{{ json .Provenance }}' | head -c 400

# GitHub artifact attestation (signed by the release workflow of this repo)
gh attestation verify oci://ghcr.io/marcatos/cuearr:v0.X.Y --repo marcatos/cuearr
```

Verify a binary:

```bash
gh release download v0.X.Y --repo marcatos/cuearr --pattern 'cuearr-v0.X.Y-linux-amd64.tar.gz'
gh attestation verify cuearr-v0.X.Y-linux-amd64.tar.gz --repo marcatos/cuearr
```
