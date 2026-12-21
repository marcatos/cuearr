# Changelog

All notable changes to Cuearr are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.0.0] - 2026-12-21

### Fixed
- **Multi-disc Lidarr import waits for the last disc:** Lidarr refuses a single disc of a multi-disc release ("Has missing tracks"), so the first disc of a grouped box set used to end `import_status=failed` even though Lidarr imported its tracks with the last disc, and the safety-net poller kept re-sending it. Automatic import requests (after a split, the poller, publication recovery) for an album folder whose manifest still lacks discs are now `skipped` with "waiting for disc N of M…". When the complete folder is imported, the other disc jobs in the manifest are marked `imported` too. **Retry Lidarr import** still sends the folder as it is.

### Documentation
- **v1.0.0 soak gate (#39):** `docs/soak-2026-12-21.md` records the 7-day container soak (504 albums / 505 jobs, 0 damaged originals, 0 unexpected restarts, daily backups verified), the Go soak harness (113h 22m, 309,250 albums, 0 failures; OOM tracked post-v1 in #59) and the 48-hour `v0.13.0` verification soak (151,087 albums, 0 failed, mid-split kill recovered).
- **Live multi-disc Lidarr proof (B10 #1):** `docs/lidarr-multidisc-proof-2026-12-14.md`: Lidarr 3.1.6 imported a CD1/CD2 box set grouped by v0.13.0 as one 26-track album, with `DISCNUMBER`/`DISCTOTAL` tags. A re-rip of disc 1 left the disc 2 files byte-identical (same inodes), and Lidarr replaced the album on the next full import.

## [0.13.0] - 2026-12-14

### Added
- **Multi-disc folder grouping:** discs in sibling folders (`CD1/`, `CD2/`, `Disc 2`, `CD 2 of 3`, each with its own CUE) now publish into one `Artist - Album (Year)` folder instead of failing the second disc with `album folder already holds another disc of this album`. Each disc replaces only its own tracks (a re-rip of disc 1 leaves disc 2 alone); the tracks already there are hard-linked, or copied where links are unsupported, into the new folder before the usual atomic swap, and tracks Lidarr already imported are not brought back. `.cuearr-publication.json` records `discs` (disc, job, files, PCM proof) and `disc_total`; manifests written before this release are read from their `1-01` file names. The job log says which discs stayed. `cuearr check --out` previews the join (`Joins:` line, `joins_discs` in `--json`).
- **Disc marker dropped from the album title:** a trailing marker for the sheet's own disc (`Album (CD2)`, `Album - Disc 2 of 3`, `Album [Disk 2]`) is removed from the `ALBUM` tag and the folder name, so every disc of a box set gets the same album. A marker that names another disc, is glued to a word or is the whole title is left alone.
- **`cuearr support-bundle --album <job id>`:** adds `album.json` with that job's status, import state, every attempt, the output folder name and the last 200 job log lines, with paths cut to base names and URL credentials stripped like the rest of the bundle. An unknown id exits `1` without writing an archive.
- **Mount checks in the support bundle:** every bundle now carries `mounts.json`: for the data directory, the output folder and each watch folder (`CUEARR_OUT_DIR` / `CUEARR_WATCH_DIRS` override the saved settings, as in `serve`) whether it exists, is a directory, is readable/writable by the current user (`access(2)`, nothing is created; `null` on Windows) and its free space, plus plain-text warnings (missing folder, output not writable, watch folder not readable, less than 1 GiB free).
- **Sidecar preview in `cuearr check`:** the report lists the artwork and rip logs that would be published with `copy_sidecar_assets` on (`sidecars` / `sidecars_skipped` in `--json`, `Sidecars:` lines in text), using the same allowlist, size caps, signature and collision rules as the publish step (`app.PreviewSidecars`, read-only).
- **Corpus:** two more `sidecar` cases (`.accurip` + upper-case `RIP.LOG` published while `.m3u` and `.txt` stay behind; hidden `.cover.jpg`/`.rip.log` skipped); three multi-disc grouping cases (`REM DISCNUMBER` siblings, `(CD1)`/`(CD2)` title markers, three `CD n of 3` folders) and `layout-sibling-disc-total-mismatch` replacing `layout-sibling-disc-collision`; 103 declared cases, gate pass.
- **Lidarr connection test reports the version:** `POST /api/v1/lidarr/test` now answers "Lidarr accepted the API key (Lidarr x.y.z)." and adds a `version` field, like the Jellyfin test.

### Changed
- **`ErrDiscCollision` is narrower:** it now refuses a sibling disc only when the published discs and the incoming sheet disagree on the disc total (or a disc number is beyond it), and still fails before the split without touching the published discs.

### Documentation
- **7-day soak (#39):** `scripts/soak.sh 168h` and the published `ghcr.io/marcatos/cuearr:v0.12.3` container started on a dedicated test container on 2026-12-12 22:33 CET. A power outage interrupted it on 2026-12-14 after about 29.5 h with 0 failures; it was restarted from zero the same day (2026-12-14 10:45 CET) on v0.12.3, and the new 7-day run ends around 2026-12-21 10:46 CET. The results go in `docs/soak-<date>.md`.
- **Lidarr queue poller live proof (#43):** `docs/lidarr-queue-proof-2026-12-12.md` records a real Transmission download that Lidarr 3.1.6 left in `importPending` then `importFailed`; the poller enqueued it once, split it and Lidarr imported the 4 tracks, with no webhook configured. README notes that Lidarr keeps its own `importFailed` queue item afterwards.

### Dependencies
- **Go modules (#46):** `modernc.org/sqlite` 1.34.5 → 1.64.0 (with `modernc.org/libc` 1.80.1, `mathutil` 1.7.1, `memory` 1.12.1) and `github.com/fsnotify/fsnotify` 1.9.0 → 1.10.1; indirect `go-humanize` 1.1.0, `go-isatty` 0.0.24, `go-strftime` 1.1.0. Schema upgrade matrix and corpus unchanged and green.
- **GitHub Actions (#47):** `actions/checkout` 4 → 7, `actions/setup-go` 5 → 7, `actions/setup-node` 4 → 7, `actions/upload-artifact` 4 → 7, `actions/download-artifact` 4 → 8, `actions/attest-build-provenance` 2 → 4, `docker/setup-buildx-action` 3 → 4, `docker/build-push-action` 6 → 7, `docker/setup-qemu-action` 3 → 4, `docker/login-action` 3 → 4, `softprops/action-gh-release` 2 → 3.

## [0.12.3] - 2026-12-12

### Documentation
- **Unraid Community Applications (#42):** README makes the CA catalog the primary Unraid install path and links the support thread; the manual template URL and Compose stay as alternatives. `docs/unraid-ca-install-2026-12-12.md` records a fresh install from the live CA feed on Unraid 7.4.1 Pro (healthy, synthetic album split, database kept across a restart).

### Fixed
- **Plex refresh after a Lidarr import:** Lidarr moves the tracks out of `/out/<album>`, so `GET /library/sections/<id>/refresh?path=<old folder>` made Plex scan an empty path. A Lidarr-imported job now requests a full section refresh (`GET /library/sections/<id>/refresh`, no `path` query), the same fix Jellyfin got in 0.12.2. The targeted `?path=` scan (with `plex_path_from/to`) is kept for jobs Lidarr did not import. The `plex refresh requested` log line now carries `mode=section` or `mode=path`.

## [0.12.2] - 2026-12-12

### Fixed
- **Jellyfin 12.4+ authentication (#44):** Jellyfin 12.4 ships with `EnableLegacyAuthorization` off, so the `X-Emby-Token` header got HTTP 401 on the Test button and on every refresh. Cuearr now sends `Authorization: MediaBrowser Token="<key>"` (refresh and `POST /api/v1/jellyfin/test`). A key with quotes, commas, spaces or control characters is refused before any request; the key never reaches logs or errors.
- **Jellyfin refresh after a Lidarr import (#44):** Lidarr moves the tracks out of `/out/<album>`, so the targeted `/Library/Media/Updated` for that folder made Jellyfin scan an empty path and index nothing. A Lidarr-imported job now triggers `POST /Library/Refresh`; the targeted update (with `jellyfin_path_from/to` and the `/Library/Refresh` fallback) is kept for jobs Lidarr did not import.
- **`watch_dirs` lost on the first settings save:** `PUT /api/v1/settings` without `watch_dirs` stored an empty list and stopped the watcher, even with `CUEARR_WATCH_DIRS` set. An omitted or `null` `watch_dirs` now keeps the current list (or the `CUEARR_WATCH_DIRS` / YAML list on a fresh database); an explicit `[]` still clears it.

## [0.12.1] - 2026-12-12

### Fixed
- Release workflow: the Windows smoke job extracts the release zip with 7-Zip when `unzip` is missing (Git Bash on GitHub windows runners). The v0.12.0 tag failed this step, so its GitHub Release was not published; v0.12.1 carries the same code.

## [0.12.0] - 2026-12-12

### Added (B10)
- **Multi-disc tags (B10-1):** every track gets `TRACKTOTAL` (tracks on its disc; a kept HTOA pregap is not counted). Albums with a disc number also get `DISCNUMBER`, plus `DISCTOTAL` and `TOTALDISCS` when the number of discs is known. The disc number comes from `REM DISCNUMBER` (`2` or `2/3`), `REM TOTALDISCS`/`REM DISCTOTAL`, the FILE order of a multi-FILE sheet, or a `CD2` / `Disc 2` / `CD 2 of 3` marker in the album title, the CUE file name or its folder. The scanner, `cuearr check` (new `disc_total` and per-track `tags` in `--json`) and the tagger share one derivation.
- **Signed webhooks (B10-2):** optional write-only `webhook_secret`. When it is set, each POST carries `X-Cuearr-Timestamp`, `X-Cuearr-Delivery` and `X-Cuearr-Signature: sha256=<HMAC-SHA256(secret, timestamp + "." + body)>`. `X-Cuearr-Delivery` is sent on every webhook and stays the same across retries. New metric `cuearr_webhook_deliveries_total{event,result}` (`ok`, `retried_ok`, `failed`). `/api/v1/diagnostics` gains a `webhook` block that lists the last 20 failed deliveries with the host only and an error class.
- **WavPack embedded CUE sheets (B10-4):** a `.wv` image with an APEv2 `Cuesheet` item (key matched case-insensitively, as written by foobar2000 and `wavpack -w`) and no sidecar `.cue` is now split like an embedded-CUE FLAC (#45): only a folder with exactly one image, at least two audio tracks, sidecar `.cue` always wins, the sheet is written to `<staging>/embedded.cue` and the watch folder is never written. Pure Go, no new binary: the footer is read at EOF or before a trailing ID3v1 tag, version 2000 only, and the tag is capped at 16 MiB and checked against the file size, so a corrupt file cannot exhaust memory. Watcher, startup scan and `cuearr check <folder|album.wv>` (`"source": "embedded-apev2"`) all see it; audio is decoded through the existing ffmpeg path and covered by the bit-exact PCM proof.
- **Release smoke matrix (B10-3):** `scripts/smoke_binary.sh` runs each release binary on a native runner (linux-amd64, linux-arm64, windows-amd64) before `release` publishes. It checks version, `--help`, `check` exit 0/1, `serve` + `healthcheck` and `support-bundle`. Pull requests that touch the release path build and smoke-test without publishing.

- `docs/releasing.md` now covers the whole release: pre-release checks (gofmt, vet, govulncheck, `CUEARR_REQUIRE_SHNTOOL=1 go test`, corpus, web tests, Unraid template tests), the local `scripts/smoke_binary.sh` run, tagging, what each `release.yml` job does (smoke matrix, SLSA provenance, SPDX SBOM, multi-arch image) and post-release verification.
- Declared corpus grows to 98 cases: box-set disc tags (`REM DISCNUMBER 2/3` in `CD2/`, a `CD2` folder marker, `Disc 3 of 3` folder) asserting `DISCNUMBER`/`DISCTOTAL`/`TRACKTOTAL`, a new `sidecar` category (real JPEG cover and rip log published byte-identical; a script renamed `cover.jpg` and an `install.sh` never published), and WavPack APEv2 embedded sheets. New manifest fields `extra_base64`, `copy_sidecars`, `sidecars`, `absent`, `embed: apev2`; an empty tag value asserts the tag is absent.

### Changed (B10)
- The rejection for a one-track embedded sheet now reads `a single-track image is not split` (was `… single-track FLAC …`), since it also covers WavPack.
- A one-FILE-per-track sheet (each FILE has one track and the track numbers are distinct) is treated as one disc: its files are now named `01 - …`, `02 - …` instead of `1-01 - …`, `2-02 - …`.
- Sibling `CD1/`, `CD2/` folders without `REM DISCNUMBER` now get disc numbers from the folder name. A second disc that targets the same album folder is now refused with `ErrDiscCollision`; before, it silently replaced the first disc. Grouping sibling discs into one folder is still planned.

### Added
- Opt-in sidecar artwork and rip logs (B9): `copy_sidecar_assets` (Settings API and web UI, off by default) copies `cover|folder|front` `.jpg/.jpeg/.png` and `album.jpg/.png` (25 MiB cap, JPEG/PNG signature checked) and `*.log` / `*.accurip` (5 MiB cap) from the album's own source folder into the published album, inside the same atomic rename as the tracks. Symlinks, directories, hidden files, devices, FIFOs, `.cue`, audio and any other name are skipped; copies are `0644` and never overwrite a track or the manifest; copied and skipped files are listed in the job log, copied ones in the manifest (`sidecars`). A skipped file never fails the job.
- The publication manifest (`.cuearr-publication.json`) records the verified PCM digest: `pcm_sha256` for a single-image album and `pcm_verified` (`source`, `pcm_sha256`) for every source image, including multi-file sheets.
- `SECURITY.md` and `CONTRIBUTING.md` explain how to attach a redacted `cuearr support-bundle` archive to a bug report.
- Bit-exact split proof (B9): before publish, the decoded PCM of the split tracks, joined in order, must have the same SHA-256 as the source image from track 1 `INDEX 01` (dropped HTOA pregap skipped; `pregap=keep` starts at 00:00:00) to EOF. Works for CD and hi-res, WAV, FLAC, WavPack/APE (via their staged FLAC decode), multi-file sheets, single-track encodes and embedded-CUE FLACs; streamed with constant memory and no new binary (WAV read in Go, FLAC via `flac -d --force-raw-format`). A mismatch fails the job before publish with `split output PCM does not match source image`; `/api/v1/metrics` adds `cuearr_verify_pcm_mismatches_total`; passing jobs log `pcm_verified=true … sha256=…`.
- `cuearr support-bundle [--db PATH] [--out FILE] [--recent N]` (B9): offline, read-only (`mode=ro`) `.tar.gz` for bug reports with `summary.json` (versions, OS/arch, schema, tool versions), `settings.redacted.json`, `env.redacted.json` and `jobs-summary.json` (counts plus the last N failed/rejected jobs and attempts). All credentials, hashes, URL user-info and query values are `[REDACTED]`, unknown `CUEARR_*` values too. Exit `0` created, `1` runtime error, `2` usage. A test seeds sentinel secrets in every credential field and asserts none appear in the archive and the database is untouched.
- `cuearr check <folder|album.cue|album.flac>` (B9): read-only preflight of one album folder. Runs the scanner's detection (sidecar or embedded CUE), encoding detection, CUE parsing and corpus policies, reads the FLAC/WAV header, previews pregap handling, track file names and lengths, the output folder and (with `--out`) the multi-disc collision check. Human-readable or `--json`; exit `0` would split, `1` rejected, `2` usage. Writes nothing: no SQLite, staging, output or temp files.
- v1.0 upgrade gate (#39): a SQL fixture per released schema (`testdata/schemas/`, v0.1.0 → schema v3) restored, migrated and recovered in CI with a per-column no-data-loss check, plus `cuearr restore` on each fixture. CI fails when a release has no fixture or the schema changes without one.
- `docs/compatibility.md`: the v1.x contract for `/api/v1`, config and `CUEARR_*` env, output layout, SQLite upgrades, CLI exit codes, container mounts and `--user 99:100`, and the deprecation policy. `docs/releasing.md` now requires the upgrade matrix and a 7-day soak before a `v1.*` tag.
- Soak harness (`internal/soak`, `scripts/soak.sh`, `docs/soak.md`): synthetic albums through scan → split → publish with crash/restart, hot backup + restore, and goroutine/heap/fd/DB-size sampling. A fast mode runs in `go test ./...`.
- Unraid Community Applications readiness (#42): `go test ./deploy/unraid` validates `cuearr.xml` (CA fields, https URLs, PNG icon, `--user 99:100`, not privileged, known `CUEARR_*` variables, masked secrets) and `ca_profile.xml` on every push. `docs/unraid-ca-submission.md` has the checklist and submission text.
- Lidarr queue poller (#43): optional `lidarr_queue_poll_interval_sec` (off by default, minimum 30 s) reads `/api/v1/queue`, maps `importPending`/`importBlocked`/`importFailed` items back through the path map and enqueues CUE+image folders through the normal fingerprinted scanner, so albums reach Cuearr without a webhook. Counters in `/api/v1/metrics` (`cuearr_lidarr_queue_*`) and diagnostics; a Lidarr outage is counted, never fatal.
- Jellyfin and Navidrome refresh after import (#44): Jellyfin `POST /Library/Media/Updated` for the published folder (fallback `/Library/Refresh`, `X-Emby-Token`, optional path rewrite) and Navidrome Subsonic `startScan` with salted token auth. Best effort next to Plex: retries twice on network errors/5xx, never changes job or import status, secrets write-only and redacted, URLs validated on save, `cuearr_media_refresh_total{server,result}` in metrics. See `docs/media-servers.md`.
- FLAC images with an embedded CUE sheet and no sidecar `.cue` (#45): pure-Go reader for the `CUESHEET` Vorbis comment (preferred, has titles) and the `CUESHEET` metadata block. Only a folder with no `.cue` and exactly one FLAC is considered, the sheet needs at least two audio tracks, a sidecar `.cue` always wins, and the extracted sheet is written to the job's staging folder. Watcher, startup scan, Lidarr webhook and queue poller all pick these albums up; the fingerprint covers the embedded sheet.

- Settings **Test Jellyfin connection** and **Test Navidrome connection** buttons (`POST /api/v1/jellyfin/test` → authenticated `/System/Info`, `POST /api/v1/navidrome/test` → Subsonic `/rest/ping` with salted token auth), single attempt, credentials never echoed.
- Declared corpus grows to 91 cases with an `embedded` category (#40, #45): `CUESHEET` tag, block, tag+block, sidecar-wins and accented CRLF sheets complete; a plain FLAC without a sheet, a one-track embedded sheet and an embedded data track are rejected at detection. Manifest fields `embed`, `embed_cue`, `keep_sidecar`, `embed_tags`.

### Changed
- The declared corpus now generates seeded pseudo-random audio instead of digital silence, so the bit-exact proof catches any sample offset in every case.
- Diagnostics export scrubs every persisted credential through the shared `Settings.SecretValues` list (also used by the support bundle), including URL passwords and webhook query secrets.
- Startup refuses a database written by a newer schema (`database schema is newer than this cuearr`) instead of running older code on it, and checks every `jobs` column after migrating.

### Fixed
- Lidarr command wait: when the timeout expired while a poll request was in flight, the job failed with a generic request error instead of `lidarr command N timed out`. Also removes the timing flake in `TestClientRequestImportTimesOutWhileCommandRuns` under parallel CPU load.
- Unraid template: the watch override was `CUEARR_WATCH_DIR`, which cuearr does not read; it is now `CUEARR_WATCH_DIRS`. `docs/branding/cuearr-icon.png` was a JPEG with a .png name and is now a real 512×512 PNG.
- `cuearr restore` and the backup tests failed on Windows with `out of memory`: the read-only check built `file://C:/...`, so SQLite took the drive letter as the URI authority and rejected it. The same bug hit relative `--from` paths on every OS. Backup paths are now made absolute and passed as `file:///...` with spaces, `#`, `?` and `%` escaped.

## [0.11.0] - 2026-12-12

First B7 (v1.0 readiness) release: [#41](https://github.com/marcatos/cuearr/issues/41) supported toolchain and verifiable images, [#40](https://github.com/marcatos/cuearr/issues/40) declared corpus.

### Added
- Declared corpus of 83 synthetic cases (`testdata/corpus/manifest.yaml`) run through the real pipeline by the CI job `corpus`, with a pass-rate report in the job summary and `docs/corpus-report.md`; the job fails on any false completed or a completed pass rate under 95% (#40).
- `govulncheck` in CI, SBOM + SLSA provenance (`mode=max`) and GitHub artifact attestations on release images and binaries, Dependabot for Go modules, Actions and Docker bases (#41).

### Changed
- Go 1.27.5 from `go.mod` for CI, release and the image; `golang` and `debian:trixie-slim` bases pinned by digest (#41).
- Upgraded go-oidc v3.22.0 and go-jose v4.1.9 (fixes GO-2026-6813, GO-2026-6812, GO-2026-6810, GO-2026-4945), x/crypto, x/oauth2, x/sys, x/text.

### Fixed
- CUE sheets with classic Mac CR-only line endings are parsed (#40).
- Latin-1/Windows-1252 sheets with an accent pair such as "ção" are no longer decoded as Shift-JIS (#40).
- A 16-bit 44.1 kHz image with audio before track 1 INDEX 01 no longer fails under the default pregap drop: shntool's extra pregap file is discarded (#40).

## [0.10.4] - 2026-12-11

Closes batch B5 ([#28](https://github.com/marcatos/cuearr/issues/28)).

### Added

- The Docker image has a native `HEALTHCHECK`. It runs the new `cuearr healthcheck` command, which reads `http_addr` (or `CUEARR_HTTP_ADDR`) from the config and GETs `/api/v1/health` on loopback. No curl or wget is added to the image. CI builds the image on every push, runs it as `--user 99:100` with `nobody:users` appdata, and waits for `healthy`.
- UTF-16 LE and BE CUE sheets with a byte order mark (EAC and foobar2000 "Unicode" output) are converted to UTF-8 and split.
- CI restores a populated database with `cuearr backup` / `cuearr restore` into a fresh `data_dir`, runs the startup steps, and checks that every job, attempt log, import state, Lidarr command id, and setting is unchanged. A backup in the first SQLite schema is restored and upgraded too.

### Fixed

- A disc in a sibling folder (`CD1/`, `CD2/`, one CUE each with `REM DISCNUMBER`) no longer replaces a different disc another job already published into the same `Artist - Album (Year)` folder. The job fails before the split with `album folder already holds another disc of this album`; the published disc is untouched. Retrying the same job, re-ripping the same disc, or a folder Lidarr already emptied still works.
- A CUE sheet with a non-audio track (`MODE1/2352`, `MODE2/2352`, `CDG`) is rejected at detection instead of cutting data as audio. UTF-16 without a byte order mark is rejected with a message instead of parsing to an empty sheet.
- Opening a `jobs` table that lacks `started_at` or `finished_at` adds the columns instead of failing on the first read.

### Documentation

- [Corpus policies](docs/corpus-policies.md) list inter-track gaps (appended to the previous track), ignored `PREGAP`/`POSTGAP`/`INDEX 02+`, data tracks, UTF-16, and sibling disc folders, and name the test for each class.
- The roadmap adds B7 (v1.0 readiness & distribution) and B8 (operator experience & media ecosystem).

## [0.10.3] - 2026-12-11

### Fixed

- The Unraid template now passes `--user 99:100`. The image runs as uid 1000, but Unraid creates the appdata share as `nobody:users`, so a container started from the old template stopped at `unable to open database file`. Checked on Unraid 7.4.0 Pro: the container runs, the web UI answers, and a CUE album splits and imports.

## [0.10.2] - 2026-12-11

### Fixed

- A restart during the Lidarr command wait no longer leaves the job at `import: requested`. Cuearr saves the command id before it waits. On startup it polls that command again. If the id was not saved, the command is gone, or the wait is older than the command timeout, the import is marked failed with a message that says to request it again.

## [0.10.1] - 2026-12-11

### Fixed

- A `FILE` basename may contain `..`, as in `Live... at X.flac`. A path separator, a NUL, or a name that is only `.` or `..` is still rejected.

### Added

- **Trusted proxies** is an optional CIDR list for the login lock. It is empty by default, so `X-Forwarded-For` and `X-Real-IP` are ignored. When the TCP peer is inside the list, the lock uses the rightmost untrusted address in `X-Forwarded-For`, or `X-Real-IP` when that chain is empty.

## [0.10.0] - 2026-12-11

### Added

- Audio that is not 16-bit 44.1 kHz stereo is split with `flac --skip/--until` at exact sample offsets. A CUE frame is 1/75 second, so 44.1, 48, 88.2, 96, and 192 kHz land on whole samples, including 24-bit, mono, and multichannel. The last track runs to the end of the image. With pregap kept, the audio before the first `INDEX 01` is track 0; dropped, it is not published. Each output's sample count is checked against that span. A 16-bit 44.1 kHz stereo FLAC still uses shntool. Extensible PCM WAV is read directly.
- A failed attempt waits **Retry backoff** seconds (default 15) and is not claimed while that time remains. Other queued jobs run first. The worker is still one job at a time.
- Stale login-failure entries are dropped after 10 minutes, and the map stops growing past 1024 addresses.
- A split is refused when the output volume has less than **Min free space** free (default 256 MB). The job error names that minimum.
- An optional webhook URL receives JSON when a job completes, fails terminally, or imports. Delivery retries on network errors and HTTP 5xx.
- An optional Plex library refresh runs after a successful import. It is off unless enabled, and the token stays off the wire log.
- `GET /api/v1/metrics` is Prometheus text for job counts, import outcomes, and split durations. It is off until enabled and still requires auth.
- Settings and the login form label their fields, and failed actions use an alert so a screen reader hears them. Keyboard focus is visible.

### Changed

- The Lidarr command wait defaults to 10 minutes and is the **Lidarr command timeout** setting. It also blocks a second scan of the same job until that wait has passed. A claim that loses a race is not reported as a poll failure.
- A decoded APE/WavPack FLAC stays in the job staging directory and is removed when the job finishes, including when the split fails.

## [0.9.0] - 2026-12-11

### Added

- APE and WavPack images are decoded to FLAC with ffmpeg, then split. PCM WAV is still split directly. CI encodes a WavPack fixture with `wavpack` and splits it with shntool.
- Pregap audio can be kept as track 0. The default remains drop. Settings has "Keep pregap audio as track 0".
- The empty queue explains what to drop in the watch folder and links to troubleshooting. Settings can test the saved Lidarr URL and API key.

### Changed

- v0.8.0 rejected APE and WavPack. v0.9.0 accepts them when ffmpeg is installed. The container image includes ffmpeg.

## Upgrade notes

These are the behavior changes an existing install must notice.

### From 0.10.1 to 0.10.2

- Jobs that were waiting on Lidarr when Cuearr stopped are finished on the next start. A failed resume can be requested again from the job page. The command timeout is unchanged.

### From 0.10.0 to 0.10.1

- Image names such as `Live... at X.flac` are accepted. `../secret.flac`, `disc/album.flac`, and a name that is only `..` are still rejected.
- **Trusted proxies** stays empty. The login lock keeps using the TCP address until that list contains the proxy CIDR. Set it only for a proxy you run that overwrites `X-Forwarded-For`.

### From 0.9.0 to 0.10.0

- 16-bit 44.1 kHz stereo is still split with shntool. Every other layout uses `flac --skip/--until`. One CUE frame is 1/75 second. 44.1, 48, 88.2, 96, and 192 kHz are exact; other rates truncate to a whole sample. A WAV with more than two channels must be WAVE_FORMAT_EXTENSIBLE.
- **Retry backoff** defaults to 15 seconds. The worker still runs one job at a time, so a retry no longer blocks the queue for the whole backoff.
- **Min free space** defaults to 256 MB. A job whose output volume is below that stops before the split, with an error that names the minimum.
- **Lidarr command timeout** defaults to 600 seconds. That wait is also the cooldown before the same job can be scanned again.
- Webhook, Plex refresh, and `/metrics` stay off until Settings turns them on. Saving Settings with a blank Plex token or Lidarr API key keeps the stored secret.
- Login failures are still counted per TCP address. Entries older than 10 minutes are dropped, and the map holds at most 1024 addresses.
- Cookie writes still need `X-Cuearr-Request: 1`. API-key clients do not.

### From 0.8.0 to 0.8.1

- There is no `ghcr.io/marcatos/cuearr:v0.8.0` image. The tag's release build failed. Use **v0.8.1** or newer.
- Writes that authenticate with the session cookie (save settings, scan, retry, import, logout) must send `X-Cuearr-Request: 1`. The bundled UI does. Clients that only send `X-Api-Key` are unchanged.
- Eight failed passwords from the same TCP address lock login for ten minutes (`429 too many login attempts`).

### In 0.8.0

- APE and WavPack images were rejected before the split. Later releases decode them with ffmpeg instead.
- A CUE sheet that is not UTF-8 is read as Shift-JIS or Windows-1252. A UTF-8 BOM is stripped.

## [0.8.1] - 2026-12-11

### Fixed

- The module stays on Go 1.23, which is the toolchain in the release image. The v0.8.0 image build stopped because `go.mod` asked for Go 1.24. That tag is unchanged; this patch publishes the image.
- The release job downloads only the binary artifacts, so a failed image build cannot block the GitHub Release.

### Added

- Login locks for ten minutes after eight failed passwords from the same TCP address.
- Cookie-authenticated POST, PUT, and DELETE require `X-Cuearr-Request: 1`. The web UI sends it. API-key clients do not need it.
- [Reverse proxy](docs/reverse-proxy.md) notes the public health check, the uid 1000 container user, and the session cookie.
- [Checkpoint 2026-12-11](docs/checkpoint-2026-12-11.md) records the 90-day reading: Lidarr Path C is proved, Plex and Unraid are not, and there is no tester cohort yet.

### Added

- CI runs a real shntool split of a two-`FILE` CUE (two tracks on each image). A live run of that shape is recorded in [the 2026-12-11 note](docs/multifile-live-2026-12-11.md).

## [0.8.0] - 2026-12-11

### Added

- CUE text is read as UTF-8 (a BOM is stripped). Bytes that are not UTF-8 are read as Shift-JIS when they form Shift-JIS pairs, and as Windows-1252 otherwise.
- A `FILE` with a single track is encoded to one FLAC. shntool is not asked to cut an index that is only `00:00:00`.

### Changed

- APE and WavPack images are rejected before a split, with a job-page hint. Pregap audio before the first `INDEX 01` is not published as a track. File names stop at 80 characters.
- [Troubleshooting](docs/troubleshooting.md), the [Plex-after-import](docs/plex-after-import.md) flow, and a [beta announcement draft](docs/beta-announcement.md) for the maintainer to post.
- Onboarding names the fixture folder `Cuearr Test - Fixture Album`.

## [0.7.0] - 2026-12-11

### Added

- A CUE sheet with several `FILE` images in the same folder is split into one `Artist - Album (Year)` directory. Each image is verified on its own. Disc numbers come from `REM DISCNUMBER`, or from the order of the `FILE` lines when that tag is absent.
- A missing image, or a `FILE` name that is a path, fails the job with a message that names the file. The job page tells the operator to put every named audio file next to the CUE sheet.

## [0.6.1] - 2026-12-11

### Added

- The dashboard counts Lidarr import outcomes for completed jobs: not requested, waiting, imported, failed, and skipped.

### Changed

- The compatibility matrix points at the 2026-12-10 live Path C proof. That path is still not part of CI.

## [0.6.0] - 2026-12-11

### Added

- GitHub Actions runs the web UI tests (`node --test web/app.test.js`) next to `go test`.
- Lidarr `DownloadedAlbumsScan` is polled until the command finishes. Cuearr records `imported` only when Lidarr reports success.
- Published album folders are `Artist - Album` or `Artist - Album (Year)`, which is the leaf Lidarr's download scanner can parse. Track files are named from the CUE sheet (`NN - Title.flac`).
- Tags written with metaflac include `ALBUMARTIST` and `DATE` when the CUE sheet has them.
- A missing album performer uses the shared track performer, or `Various Artists` when the track performers differ. `REM DISCNUMBER` keeps one album folder and prefixes track files as `D-NN`. Unicode titles are kept. Windows reserved names are rewritten.
- The job page names import states (not requested, waiting on Lidarr, imported, failed, skipped) and offers another request after a skip or failure.
- `cuearr backup` writes a consistent SQLite snapshot. `cuearr restore` checks integrity and refuses a locked database. Opening the database records schema version 1. See [SQLite backup](docs/sqlite-backup.md).
- [Corpus policies](docs/corpus-policies.md) list the albums this version accepts and rejects.
- A live Path C import against Lidarr 3.1.6 is recorded in [the 2026-12-10 proof](docs/lidarr-pathc-proof-2026-12-10.md).

### Fixed

- An import that was skipped or failed can be requested again. Only `imported` is terminal.
- Docker smoke bind-mounts are writable by the container user (uid 1000). The 2026-12-10 smoke run succeeded.
- Audio-tool CI jobs run on `ubuntu-24.04`. `ubuntu-latest` is 26.04 and does not ship `shntool`, `cuetools`, `flac`, `sox`, or `ffmpeg`.

### Changed

- README, onboarding, and the competitive comparison describe this release, including PCM WAV+CUE and the separate Lidarr import state.

[Unreleased]: https://github.com/marcatos/cuearr/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/marcatos/cuearr/compare/v0.13.0...v1.0.0
[0.13.0]: https://github.com/marcatos/cuearr/compare/v0.12.3...v0.13.0
[0.12.3]: https://github.com/marcatos/cuearr/compare/v0.12.2...v0.12.3
[0.12.2]: https://github.com/marcatos/cuearr/compare/v0.12.1...v0.12.2
[0.12.1]: https://github.com/marcatos/cuearr/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/marcatos/cuearr/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/marcatos/cuearr/compare/v0.10.4...v0.11.0
[0.10.4]: https://github.com/marcatos/cuearr/compare/v0.10.3...v0.10.4
[0.10.3]: https://github.com/marcatos/cuearr/compare/v0.10.2...v0.10.3
[0.10.2]: https://github.com/marcatos/cuearr/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/marcatos/cuearr/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/marcatos/cuearr/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/marcatos/cuearr/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/marcatos/cuearr/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/marcatos/cuearr/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/marcatos/cuearr/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/marcatos/cuearr/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/marcatos/cuearr/compare/v0.5.1...v0.6.0
