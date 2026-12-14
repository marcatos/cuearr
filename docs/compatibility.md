# Compatibility contract (v1.x)

From `v1.0.0` Cuearr follows [Semantic Versioning](https://semver.org/). This page is the contract: anything listed under **stable** keeps working, unchanged, for every `v1.*` release. Breaking any of it needs `v2.0.0`. Anything not listed (log text, internal packages, UI layout, metrics beyond the names below) may change in a minor release.

## HTTP API: `/api/v1/*`

Stable routes:

| Method | Route |
|---|---|
| GET | `/api/v1/health` (no auth) |
| POST | `/api/v1/login`, `/api/v1/logout` |
| GET | `/api/v1/auth/oidc/login`, `/api/v1/auth/oidc/callback` |
| GET, POST | `/api/v1/jobs` |
| POST | `/api/v1/jobs/scan` |
| GET | `/api/v1/jobs/{id}` |
| POST | `/api/v1/jobs/{id}/retry`, `/api/v1/jobs/{id}/import` |
| POST | `/api/v1/hooks/lidarr` |
| POST | `/api/v1/lidarr/test` |
| GET, PUT | `/api/v1/settings`; PUT `/api/v1/settings/auth` |
| GET | `/api/v1/diagnostics`, `/api/v1/metrics` |

- Auth stays: session cookie, `X-Api-Key`, OIDC.
- Response fields are never removed or renamed and never change type. New fields may appear; clients must ignore unknown fields.
- Job `status` values are `queued`, `running`, `publishing`, `completed`, `failed`; import status values are `none`, `requested`, `imported`, `failed`, `skipped`. A new value is a minor change and is listed in the changelog.
- Status codes for an existing case do not change (for example `409` when retrying a job that is not `failed`).
- A future `/api/v2` would run next to `/api/v1` for at least one minor release.

## Configuration

- YAML keys `http_addr`, `data_dir`, `watch_dirs`, `out_dir`, `in_place`, `engine`, `log_level`, `cookie_secure` keep their meaning and defaults.
- Environment variables `CUEARR_HTTP_ADDR`, `CUEARR_DATA_DIR`, `CUEARR_WATCH_DIRS`, `CUEARR_OUT_DIR`, `CUEARR_ENGINE`, `CUEARR_LOG_LEVEL`, `CUEARR_COOKIE_SECURE`, `CUEARR_INITIAL_PASSWORD`, `CUEARR_API_KEY`, `CUEARR_OIDC_*` keep their names and precedence (environment over file).
- Settings stored in SQLite (Lidarr, Plex, retries, pregap, free-space floor, webhook, metrics, auth) are read by every later `v1.*`. A setting added later gets a default that keeps old behaviour.
- `CUEARR_REQUIRE_SHNTOOL`, `CUEARR_CORPUS_*` and `CUEARR_SOAK_*` are test switches, not part of the contract.

## Split verification

- A job reaches `completed` only after the published tracks are proven bit-exact: the SHA-256 of their decoded PCM, joined in order, equals the source image PCM from track 1 `INDEX 01` (or 00:00:00 with `pregap=keep`) to the end. A mismatch fails the job before publish (`split output PCM does not match source image`). `/api/v1/metrics` exposes `cuearr_verify_pcm_mismatches_total` (counter since start).

## Output on disk

- Album folder `Artist - Album (Year)` (or `Artist - Album` without a year) under `out_dir`; track files `NN - Title.flac`, and `D-NN - Title.flac` for multi-disc sets.
- `.cuearr-publication.json` in a published folder stays readable by every `v1.*` (it drives crash recovery). Fields are only added, never renamed: `job_id`, `files`, and the optional `pcm_sha256`, `pcm_verified`, `sidecars`, `disc_total` and `discs` (`[{disc, job_id, files, pcm_verified}]`, added with multi-disc folder grouping); readers must ignore unknown fields.
- Originals are never modified or deleted.

## SQLite database

- **Forward upgrades:** every `v1.*` opens and migrates a database written by any earlier release, including all `v0.*` schemas, with no lost jobs, attempts, import state or settings. CI proves it with one fixture per released schema (`testdata/schemas/`, `internal/adapters/store/sqlite/upgrade_matrix_test.go`, and `cuearr restore` in `cmd/cuearr/schema_fixtures_e2e_test.go`). Migrations only add columns, indexes and tables.
- **Interrupted jobs:** a job left `running` is re-queued at startup; a job left `publishing` is completed or re-queued from its publication manifest.
- **No downgrades:** an older binary refuses a newer schema (`database schema is newer than this cuearr`) and leaves the file untouched. Before upgrading run `cuearr backup`; to go back, stop Cuearr, `cuearr restore` that backup and start the older image. See [SQLite backup](sqlite-backup.md).

## CLI

- Subcommands `serve`, `version`, `healthcheck`, `backup`, `restore`, `check`, `support-bundle` and their current flags (`--config` everywhere, `backup --out`, `restore --from`, `healthcheck --url` and `--timeout`, `check --json`, `--pregap` and `--out`, `support-bundle --db`, `--out`, `--recent` and `--album`) keep working.
- `cuearr check <folder|.cue|.flac>` is read-only and keeps its exit codes: `0` the folder would be split, `1` rejected or not an album, `2` usage error. The `--json` report keeps its existing fields (`verdict` = `would_split` or `rejected`, `error`, `source`, `encoding`, `album_dir`, `tracks`, `warnings`, …); new fields may be added.
- `cuearr support-bundle [--db PATH] [--out FILE] [--recent N] [--album ID]` opens the database read-only (`mode=ro`), never writes the data, watch or output folders and never overwrites `--out`. Exit codes: `0` archive created, `1` runtime error (database missing or unreadable, output not writable), `2` usage error. The archive keeps one root folder `cuearr-support-bundle/` with `summary.json`, `settings.redacted.json`, `env.redacted.json`, `jobs-summary.json` and `mounts.json` (plus `album.json` with `--album`); new files and fields may be added. Secrets are always `[REDACTED]`.
- Exit codes: `0` success, `1` command failed (including an unhealthy `healthcheck`), `2` usage error or unknown command.

## Container

- Image `ghcr.io/marcatos/cuearr`, tags `vX.Y.Z` and `latest` (newest release).
- Port `8787`; mounts `/data` (database, session key), `/watch`, `/out`; config at `/etc/cuearr/cuearr.yaml`.
- Runs as a non-root user (uid 1000 by default) and supports any uid/gid that owns the mounts; `--user 99:100` (Unraid `nobody:users`) is tested in CI.
- The native `HEALTHCHECK` (`cuearr healthcheck`) stays; the image needs no shell tools for it.
- `linux/amd64` and `linux/arm64`.

## Deprecation policy

1. A stable item is first marked deprecated in the changelog and docs, and where possible logged once at startup or returned as a `Deprecation` response header.
2. It keeps working for at least two minor releases **and** at least 3 months after the release that deprecated it.
3. Removal happens only in the next major release.

Security fixes are the one exception: if keeping a behaviour is unsafe, it can change in a patch release, with the reason in the changelog.

## B10 additions (unreleased)

- Webhook: the `X-Cuearr-Delivery` header is always sent. `X-Cuearr-Timestamp` and `X-Cuearr-Signature` are sent only when `webhook_secret` is set. The JSON body is unchanged, so existing receivers keep working.
- Tags: `TRACKTOTAL` is added to every track. `DISCNUMBER`, `DISCTOTAL` and `TOTALDISCS` are added to multi-disc tracks. Lidarr, Plex, Jellyfin and Navidrome read these standard Vorbis comment names.
- Release binaries: linux-amd64, linux-arm64 and windows-amd64 are executed (`scripts/smoke_binary.sh`) before a release is published. darwin builds are not executed yet.
