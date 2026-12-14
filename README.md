<p align="center">
  <img src="docs/branding/cuearr-wordmark.svg" alt="Cuearr" width="420"/>
</p>

<p align="center">
  <strong>Split lossless image+CUE albums into per-track files</strong><br/>
  so Lidarr and Plex can import and play them correctly.
</p>

<p align="center">
  <a href="https://github.com/marcatos/cuearr/releases/latest"><img alt="release" src="https://img.shields.io/github/v/release/marcatos/cuearr?include_prereleases&amp;label=release"/></a>
  <a href="https://github.com/marcatos/cuearr/pkgs/container/cuearr"><img alt="ghcr" src="https://img.shields.io/badge/ghcr-cuearr-0B3D4A"/></a>
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-3ECFB2"/></a>
  <a href="https://github.com/marcatos/cuearr/issues"><img alt="issues" src="https://img.shields.io/github/issues/marcatos/cuearr"/></a>
</p>

---

## Status

**v0.13.0** is the current release: [binaries + notes](https://github.com/marcatos/cuearr/releases/tag/v0.13.0), container [`ghcr.io/marcatos/cuearr:v0.13.0`](https://github.com/marcatos/cuearr/pkgs/container/cuearr) (`:latest` tracks the newest tag). Changes on `main` that are not in that image are under **Unreleased** in the [changelog](CHANGELOG.md). See [releasing](docs/releasing.md).

**Shipped:** **B1**–**B3** (verified splits, [file reliability](docs/file-reliability.md), [assisted beta](docs/beta.md)) · **B4** Lidarr import state/connector + WAV+CUE · **B6** [competitive comparison](docs/competitive-comparison.md) · **B5** [corpus policies](docs/corpus-policies.md) and [SQLite backup](docs/sqlite-backup.md)

**Later (B5):** [#29](https://github.com/marcatos/cuearr/issues/29) Unraid verified (done 2026-12-11) · [#10](https://github.com/marcatos/cuearr/issues/10) native engine (deferred).

**Roadmap:** [Project board](https://github.com/users/marcatos/projects/1) · [Milestones](https://github.com/marcatos/cuearr/milestones) · [product strategy](docs/product-strategy-2026-09-10.md) · [batches B1–B8](docs/roadmap-batches.md) · [v1 compatibility contract](docs/compatibility.md) · [Issues](https://github.com/marcatos/cuearr/issues)

**Verified integration (B1 + B4):** [Lidarr/Plex demo path](docs/lidarr-plex-demo.md) (incl. Path C import request) · [compatibility matrix](docs/compatibility-matrix.md) (automated tests; Docker smoke [succeeded](https://github.com/marcatos/cuearr/actions/runs/48550641879) on 2026-12-10). One live Lidarr import is recorded in the [Path C proof](docs/lidarr-pathc-proof-2026-12-10.md). Plex playback stays an operator check.

**Beta:** [10-minute onboarding](docs/onboarding.md) first (synthetic album, no Lidarr) · then [recruitment + reporting](docs/beta.md). Settings are listed in [settings](docs/settings.md). The overnight review is in [review 2026-12-11](docs/review-2026-12-11.md).

## Why choose Cuearr

Many music downloads still ship as **one big FLAC, WAV, APE, or WavPack image plus a `.cue` sheet**. That layout is fine for archival players. It is a poor fit for the *arr + Plex stack. APE and WavPack are decoded to FLAC with ffmpeg. 16-bit 44.1 kHz stereo is split with shntool. Every other rate and bit depth is split at exact CUE sample offsets.

| Without an automated companion | With Cuearr (goal) |
|--------------------------------|---------------------|
| Lidarr often sees a single “track” or fails quality/match expectations | Per-track FLACs under `out_dir` ([verified split cases](docs/compatibility-matrix.md)) |
| Plex Music shows one file, weak track browsing | Intended: per-track library after Lidarr import ([Plex not verified in CI](docs/lidarr-plex-demo.md#plex-music)) |
| Manual splitting for each album | Watch folder + Lidarr webhook/script ([demo path](docs/lidarr-plex-demo.md)) |

Cuearr is one of several FLAC/CUE tools. Choose it as a dedicated Lidarr
companion when verified completion, staging-before-publish, content
fingerprinting, and actionable diagnostics matter. See the
[competitive comparison](docs/competitive-comparison.md) for when Unpackerr,
Splittarr, or Flacon is a better fit. Flow: watch (or hook) → split
(shntool for 16-bit 44.1 kHz stereo, `flac` sample offsets otherwise) →
verify → publish ready tracks where Lidarr looks.

## What it does

- **Watch folders** — detects one image + one `.cue`, queues a job, and writes tracks under a collision-safe album subdirectory of `out_dir` (or in-place)
- **Verified completion** — a job becomes `completed` only after track count, FLAC decode, duration, and CUE tags (TITLE, ARTIST, ALBUM, TRACKNUMBER) match. Output is staged, then published. Originals stay in place
- **Inputs** — FLAC, WAV, APE, and WavPack plus one `.cue`, including several `FILE` images in the same folder. 16-bit 44.1 kHz stereo is split with shntool. 24-bit, 48 kHz, 96 kHz, and 192 kHz audio is split with `flac` at sample offsets from the CUE clock (75 frames per second). Extensible PCM is read directly. APE and WavPack are decoded with ffmpeg first. Without a `.cue`, a single FLAC with an embedded `CUESHEET` (Vorbis comment or block) or a single WavPack with an APEv2 `Cuesheet` tag is split too, when the embedded sheet has at least two audio tracks; a sidecar `.cue` always wins. A second `.cue` or a path-like `FILE` name is rejected. See [corpus policies](docs/corpus-policies.md).
- **Lidarr Connect** — `POST /api/v1/hooks/lidarr` (+ [custom script](scripts/lidarr-custom-script.sh)); understands real Connect payloads (`trackFiles[].path`, Lidarr env vars). Webhook test payloads are accepted
- **Lidarr import** — optional. After a verified split, Cuearr requests `DownloadedAlbumsScan` and waits until Lidarr finishes the command. **Lidarr command timeout** defaults to 10 minutes and is also how long Cuearr waits before starting a second scan of the same job. The published folder is `Artist - Album` or `Artist - Album (Year)`. Split status and import status stay separate; a failed or skipped import can be requested again. CI uses a fake Lidarr. One live import is in the [Path C proof](docs/lidarr-pathc-proof-2026-12-10.md)
- **Embedded UI** — queue (`queued`, `running`, `publishing`), history/logs, settings, manual retry, and Lidarr import status (`Not requested`, `Waiting on Lidarr`, `Imported`, `Import failed`, `Skipped`) on port **8787**
- **Auth** — local password, API key (`X-Api-Key`), optional **OIDC** (e.g. Authentik) with email-domain allow-list + `email_verified`. Redacted diagnostics export
- **Engine** — shntool for 16-bit 44.1 kHz stereo, and `flac` sample offsets for every other layout (cuetools, flac, and ffmpeg are in the container). The native Go splitter is deferred; selecting it returns `400` ([#10](https://github.com/marcatos/cuearr/issues/10))
- **Persistence** — SQLite jobs + settings; UI settings apply at runtime (watcher restart when watch dirs change); [job fingerprint](docs/fingerprint.md) includes the full image content hash. [Backup, restore, and migrations](docs/sqlite-backup.md)
- **Packaging** — binary releases, Docker/Compose, Helm, Proxmox LXC script, Unraid template (verified on Unraid 7.4.0 Pro with Docker, see [the live check](docs/unraid-plex-live-2026-12-11.md))

## Start here

1. **Ten minutes, no Lidarr.** Follow [onboarding](docs/onboarding.md): Docker, the synthetic two-track album, UI login, job `completed`, FLACs under `out/`.
2. **Then Lidarr.** Follow [the demo path](docs/lidarr-plex-demo.md) (webhook or script, then optional import request). Confirm that path on your own Lidarr and Plex; CI does not.
3. **Another installer** only if you are not using Docker. Use the table below. The [compatibility matrix](docs/compatibility-matrix.md) lists what is already proven.
4. **When a job fails,** use [troubleshooting](docs/troubleshooting.md). A short beta note for maintainers to post is in [the announcement draft](docs/beta-announcement.md). Proxy and cookie notes are in [reverse proxy](docs/reverse-proxy.md).

## Not in scope

Cuearr does **not** replace Lidarr (matching/metadata), does not transcode to lossy, and does not manage your music library UI beyond the split queue.

## Homelab install paths

Pick what you already run:

| Platform | Start here |
|----------|------------|
| **Docker Compose** | [`deploy/docker`](deploy/docker) |
| **Unraid** | [Community Applications](https://ca.unraid.net/apps?category=all&q=Cuearr) · [support thread](https://forums.unraid.net/topic/201591-support-cuearr-split-imagecue-albums-for-lidarrplex/) · [`deploy/unraid/cuearr.xml`](deploy/unraid/cuearr.xml) · [CA install check](docs/unraid-ca-install-2026-12-12.md) |
| **Proxmox VE** | [`deploy/proxmox/cuearr-install.sh`](deploy/proxmox/cuearr-install.sh) |
| **Kubernetes** | [`deploy/helm/cuearr`](deploy/helm/cuearr) |
| **Bare metal / LXC binary** | [Releases](https://github.com/marcatos/cuearr/releases) or build below |

Image: [`ghcr.io/marcatos/cuearr`](https://github.com/marcatos/cuearr/pkgs/container/cuearr) (`linux/amd64`, `linux/arm64`) — includes `shntool`, `cuetools`, `flac`.

### Docker Compose (fastest smoke test)

```bash
cd deploy/docker
export CUEARR_INITIAL_PASSWORD='choose-a-strong-password'
docker compose up -d --build
```

Open **http://\<host\>:8787**. Volumes: `cuearr-data` → `/data`, `./watch` → `/watch`, `./out` → `/out` (paths relative to `deploy/docker`). Override with `CUEARR_WATCH_DIR` / `CUEARR_OUT_DIR`. Container user is **UID 1000**. The image has a native `HEALTHCHECK` (`cuearr healthcheck`, no curl or wget), so `docker ps` shows `healthy` once `/api/v1/health` answers with SQLite ok.

### Unraid

**Recommended: Community Applications.** Cuearr is in the [Unraid Community Applications catalog](https://ca.unraid.net/apps?category=all&q=Cuearr) (marcatos' Repository). Support thread: [[Support] Cuearr](https://forums.unraid.net/topic/201591-support-cuearr-split-imagecue-albums-for-lidarrplex/).

1. **Apps** tab → search `Cuearr` → **Install**.
2. Map **appdata** → `/data` (default `/mnt/user/appdata/cuearr`), incoming image+CUE → `/watch`, Lidarr-ready tracks → `/out`.
3. Set `CUEARR_INITIAL_PASSWORD` (required on first boot unless you set `CUEARR_API_KEY`).
4. Leave **Extra Parameters** at `--user 99:100`. The image runs as uid 1000, and Unraid creates the share folders as `nobody:users` (99:100), so without it Cuearr stops with `unable to open database file`.
5. **Apply**. The container reports `healthy` within a minute; the Web UI is on port 8787.

A fresh install from the live CA feed was checked on Unraid 7.4.1 Pro on 2026-12-12 ([record](docs/unraid-ca-install-2026-12-12.md)).

**Manual template (without CA):** Docker → Add Container → Template URL `https://raw.githubusercontent.com/marcatos/cuearr/main/deploy/unraid/cuearr.xml`, or copy [`cuearr.xml`](deploy/unraid/cuearr.xml) into `/boot/config/plugins/dockerMan/templates-user/`, then follow steps 2–5. Docker Compose (above) also works on Unraid.

Icon URL (CA / template):  
`https://raw.githubusercontent.com/marcatos/cuearr/main/docs/branding/cuearr-icon.png`

### Proxmox

On the **PVE host** (root):

```bash
bash deploy/proxmox/cuearr-install.sh
```

Creates a Debian LXC, installs split tools, pulls the latest GitHub release binary, enables `cuearr.service`, data under `/var/lib/cuearr`, UI on **:8787**. Inside an existing CT: `bash cuearr-install.sh --inside`.

### Helm

```bash
helm upgrade --install cuearr ./deploy/helm/cuearr \
  --set auth.initialPassword='choose-a-strong-password' \
  --set persistence.watch.hostPath=/srv/cuearr/watch \
  --set persistence.out.hostPath=/srv/cuearr/out
```

Defaults to UID/GID **1000** + `fsGroup`; hostPath installs can use the chart’s ownership init container (`hostPathOwnershipInit`). Prefer PVC when you can. Details in [`values.yaml`](deploy/helm/cuearr/values.yaml).

### Binary

From [Releases](https://github.com/marcatos/cuearr/releases) (linux/macOS/Windows amd64 & arm64 where built), or:

```bash
go build -o bin/cuearr ./cmd/cuearr   # Go 1.27.5+ (see go.mod)
cp configs/cuearr.example.yaml cuearr.yaml
export CUEARR_INITIAL_PASSWORD='choose-a-strong-password'
./bin/cuearr serve -config cuearr.yaml
```

Host needs `shntool` (and friends) on `PATH` unless you only use the Docker image.

### Preflight a folder: `cuearr check`

Before pointing Cuearr (or Lidarr) at a folder, ask what would happen, without writing anything:

```bash
cuearr check "/watch/Artist - Album"            # human-readable report
cuearr check --json --pregap keep --out /out "/watch/Artist - Album"
docker exec cuearr cuearr check "/watch/Artist - Album"
```

It runs the same detection as the scanner (sidecar `.cue`, a FLAC with an embedded `CUESHEET`, or a WavPack with an APEv2 `Cuesheet` tag), reports the sheet encoding, artist/album/year/discs, every track with its start, length and output file name, the image header (FLAC STREAMINFO or WAV format and duration), pregap handling and the output folder, and lists warnings. `--out` also previews multi-disc grouping against that output root: `Joins: disc [1] …` (`joins_discs` in `--json`) when the album folder already holds other discs of the same box set, or the rejection when they belong to a different one. It is strictly read-only: no SQLite, no staging folder, no output, no temp files, and the image is not hashed. Exit code `0` = would split, `1` = rejected or not an album (the reason is printed), `2` = usage error.

### Bug-report bundle: `cuearr support-bundle`

```bash
cuearr support-bundle                                   # reads $CUEARR_DB_PATH, else $CUEARR_DATA_DIR/cuearr.db, else /data/cuearr.db
cuearr support-bundle --db /data/cuearr.db --out /tmp/bundle.tar.gz --recent 20
cuearr support-bundle --album <job id>                  # adds album.json for one failed album
docker exec cuearr cuearr support-bundle --out /data/bundle.tar.gz
```

Writes `cuearr-support-bundle-<UTC timestamp>.tar.gz` with one folder `cuearr-support-bundle/` holding `summary.json` (cuearr, Go, OS/arch, schema version, `shntool`/`flac`/`metaflac` versions), `settings.redacted.json`, `env.redacted.json` (`CUEARR_*` only) , `jobs-summary.json` (counts by status plus the last N failed or rejected jobs with their attempts) and `mounts.json` (data, output and watch folders: exists, readable/writable by this user, free space, warnings). `--album <job id>` adds `album.json` with that job's attempts, output folder name and the last 200 log lines. Every API key, token, password, password hash, OIDC/webhook/session secret, URL user-info and query value is replaced with `[REDACTED]`; unknown `CUEARR_*` variables are listed with a redacted value; job paths are reduced to file names. The database is opened with SQLite `mode=ro`, so it works while the server is stopped or will not start, and nothing in the data, watch or output folders is written. It never overwrites an existing archive. Exit code `0` = created, `1` = runtime error (missing database, unwritable output), `2` = usage error. Read the JSON before attaching it to a public issue.

## Typical *arr wiring

```text
download client
    → incomplete / staging (image + .cue)
        → Cuearr watch  OR  Lidarr Connect webhook
            → /out (per-track FLACs)
                → Lidarr import
                    → Plex Music library
```

**Lidarr webhook:** Settings → Connect → Webhook  
`POST http://<cuearr>:8787/api/v1/hooks/lidarr` with header `X-Api-Key: <key>`  
Triggers: On Download / On Import. Full walkthrough: [Lidarr/Plex demo path](docs/lidarr-plex-demo.md). Path keys: [Lidarr Connect](#lidarr-connect).

**Custom script:** [`scripts/lidarr-custom-script.sh`](scripts/lidarr-custom-script.sh) with `CUEARR_URL` + `CUEARR_API_KEY` (same endpoint as the webhook).

**Queue poller (no webhook):** Settings → Lidarr connector → *Queue poller interval* (`lidarr_queue_poll_interval_sec`, off by default, minimum 30 s). Cuearr reads Lidarr's `GET /api/v1/queue`, keeps only finished downloads in `importPending`, `importBlocked` or `importFailed`, maps `outputPath` back through the path map, and enqueues the folder when it holds a CUE+image album. Items Lidarr can already import are never touched, and the same folder is enqueued once (fingerprint dedup). After the split is imported, Lidarr still shows its original download as `importFailed`; Cuearr never edits Lidarr's queue, so remove that item from Activity yourself. Live proof: [docs/lidarr-queue-proof-2026-12-12.md](docs/lidarr-queue-proof-2026-12-12.md).

| | Webhook / custom script | Queue poller |
|---|---|---|
| Latency | Immediate | Up to one interval |
| Lidarr setup | Connect entry per instance | None beyond URL + API key |
| Missed events (Cuearr down, webhook never set) | Lost until a rescan | Picked up on the next poll |
| Metrics | – | `cuearr_lidarr_queue_*` in `/api/v1/metrics`, `lidarr_queue_poller` in diagnostics |

Both can be on at once; the second trigger for the same album is a no-op.

Response: `{"job_id":"…","created":true|false}` (idempotent per album fingerprint).

## Multi-disc box sets

Discs in one folder with one CUE sheet (`REM DISCNUMBER` per `FILE`) and discs in sibling folders (`CD1/`, `CD2/`, `Disc 2`, `CD 2 of 3`, each with its own CUE) both end up in **one** album folder, `Artist - Album (Year)`, with `1-01 - …`, `2-01 - …` file names and `DISCNUMBER` / `DISCTOTAL` / `TRACKTOTAL` tags. Each sibling disc is its own job: it joins the folder and replaces only its own tracks, so a re-rip of disc 1 never touches disc 2. A trailing disc marker in the album title (`Album (CD2)`) is dropped from the `ALBUM` tag so Lidarr and media servers see one album. Two discs whose sheets disagree on the disc total are refused instead of mixed. With Lidarr, each disc triggers its own import scan; Lidarr imports the tracks it can match and the next disc joins whatever is still in the folder. Details: [corpus policies](docs/corpus-policies.md).

## Bit-exact verification

Before any track is published, every split is checked twice: the CUE timing (track count, duration, sample count) and the audio itself. The split tracks are decoded and their PCM, joined in order, must hash (SHA-256) to the same value as the source image from track 1 `INDEX 01` to the end of the file. With `pregap=drop` the dropped hidden-track pregap is skipped in the source; with `pregap=keep` it is its own track and the proof starts at 00:00:00. WAV images are read directly; FLAC is decoded with the `flac` binary that is already required (`flac -d --force-raw-format`). A mismatch fails the job with `split output PCM does not match source image` before publish and counts in `cuearr_verify_pcm_mismatches_total`. A passing job log carries `pcm_verified=true … sha256=…`, and the album's `.cuearr-publication.json` records the same digest as `pcm_sha256` (plus `pcm_verified: [{source, pcm_sha256}]`, one entry per `FILE` image for multi-file sheets, where the single `pcm_sha256` field is left out).

## Sidecar artwork and rip logs (opt-in)

Off by default. With **Settings → Copy sidecar artwork and rip logs** (`copy_sidecar_assets`) on, Cuearr copies allow-listed files from the album's own source folder (never subfolders) into the published album folder: `cover`, `folder` and `front` `.jpg`/`.jpeg`/`.png` and `album.jpg`/`album.png` (case-insensitive, up to 25 MiB, JPEG or PNG signature required) and `*.log` / `*.accurip` rip logs (up to 5 MiB), at most 32 files. Symlinks, directories, hidden dot-files, devices and FIFOs are skipped, as are `.cue`, audio, scripts and every other name. The copies are made in the job's staging folder and move into the album in the same atomic rename as the tracks, so the album appears with all of them or none. They are written `0644`, never overwrite a track or `.cuearr-publication.json`, and are listed in the job log (`sidecar files copied:` / `sidecar skipped: name (reason)`) and in the manifest's `sidecars` field. A skipped file never fails the job, and the source folder is not changed.

## Auth (facts)

| Method | When |
|--------|------|
| Password | UI login; bootstrap `CUEARR_INITIAL_PASSWORD` |
| API key | Automation / Lidarr; bootstrap `CUEARR_API_KEY` or Settings |
| OIDC | Optional; env `CUEARR_OIDC_*` — domain allow-list requires verified email |

HTTPS reverse proxy: set `cookie_secure: true` / `CUEARR_COOKIE_SECURE=true`.

## Configuration notes

- First boot seeds watch/out/engine from YAML into SQLite; **SQLite wins afterwards**.
- `PUT /api/v1/settings` updates runtime (watcher restarts if watch dirs change). The only supported `engine` value is `shntool`; requests selecting deferred `native` return `400 Bad Request`. HTTP listen address and `data_dir` still need a process restart.
- Non–in-place jobs write under `out_dir/<album-subdir>/` so default shntool names do not collide across albums.

## Development

```bash
go test ./...
node --test web/app.test.js
bash scripts/generate_fixture.sh   # or pwsh scripts/generate_fixture.ps1
bash scripts/generate_fixture.sh testdata/e2e_album_wav wav
go test ./internal/app -run 'TestE2E_RunJobSplits' -count=1
```

The E2E split tests **skip** if `shntool` or the synthetic fixture is missing. CI sets `CUEARR_REQUIRE_SHNTOOL=1`, which turns that skip into a failure. No copyrighted audio is used.

Design / plan: [`docs/superpowers/specs/2026-09-10-cuearr-design.md`](docs/superpowers/specs/2026-09-10-cuearr-design.md) · Branding: [`docs/branding`](docs/branding)

## Lidarr Connect

1. Lidarr → **Settings → Connect** → **Webhook**
   - URL: `http://<cuearr-host>:8787/api/v1/hooks/lidarr`
   - Header: `X-Api-Key: <cuearr-api-key>`
   - On Download and/or On Import
   - Path keys (first match): `path`, `DownloadPath`, `DownloadFolder`, `lidarr_trackfile_path`, `lidarr_release_path`, `Lidarr_AddedTrackPaths` (first), `trackFiles[0].path`, then the same under `environment` / `env`. Files are reduced to the album directory.

2. Optional script: [`scripts/lidarr-custom-script.sh`](scripts/lidarr-custom-script.sh) — prefers `Lidarr_AddedTrackPaths`, `lidarr_trackfile_path`, `lidarr_release_path`.

## Contributing & support

Homelabbers and *arr users welcome. Tracker is **[GitHub Issues](https://github.com/marcatos/cuearr/issues)** only (bug / feature / split-failure templates). See [CONTRIBUTING.md](CONTRIBUTING.md). Security: [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)

### Signed webhooks

Set `webhook_secret` in Settings to sign every webhook with `X-Cuearr-Signature: sha256=HMAC-SHA256(secret, timestamp + "." + body)` (with `X-Cuearr-Timestamp` and `X-Cuearr-Delivery`). Verification snippets are in [docs/settings.md](docs/settings.md#webhook-signing-webhook_secret).
