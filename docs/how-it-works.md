# How Cuearr works

What Cuearr does with an album, what `completed` guarantees, and the facts behind auth and configuration. Options are listed in [settings](settings.md).

## What it does

- **Watch folders** — detects one image + one `.cue`, queues a job, and writes tracks under a collision-safe album subdirectory of `out_dir` (or in-place)
- **Verified completion** — a job becomes `completed` only after track count, FLAC decode, duration, and CUE tags (TITLE, ARTIST, ALBUM, TRACKNUMBER) match. Output is staged, then published. Originals stay in place
- **Inputs** — FLAC, WAV, APE, and WavPack plus one `.cue`, including several `FILE` images in the same folder. 16-bit 44.1 kHz stereo is split with shntool. 24-bit, 48 kHz, 96 kHz, and 192 kHz audio is split with `flac` at sample offsets from the CUE clock (75 frames per second). Extensible PCM is read directly. APE and WavPack are decoded with ffmpeg first. Without a `.cue`, a single FLAC with an embedded `CUESHEET` (Vorbis comment or block) or a single WavPack with an APEv2 `Cuesheet` tag is split too, when the embedded sheet has at least two audio tracks; a sidecar `.cue` always wins. A second `.cue` or a path-like `FILE` name is rejected. See [corpus policies](corpus-policies.md).
- **Lidarr Connect** — `POST /api/v1/hooks/lidarr` (+ [custom script](../scripts/lidarr-custom-script.sh)); understands real Connect payloads (`trackFiles[].path`, Lidarr env vars). Webhook test payloads are accepted
- **Lidarr import** — optional. After a verified split, Cuearr requests `DownloadedAlbumsScan` and waits until Lidarr finishes the command. **Lidarr command timeout** defaults to 10 minutes and is also how long Cuearr waits before starting a second scan of the same job. The published folder is `Artist - Album` or `Artist - Album (Year)`. Split status and import status stay separate; a failed or skipped import can be requested again. CI uses a fake Lidarr. One live import is in the [Path C proof](lidarr-pathc-proof-2026-12-10.md)
- **Embedded UI** — queue (`queued`, `running`, `publishing`), history/logs, settings, manual retry, and Lidarr import status (`Not requested`, `Waiting on Lidarr`, `Imported`, `Import failed`, `Skipped`) on port **8787**
- **Auth** — local password, API key (`X-Api-Key`), optional **OIDC** (e.g. Authentik) with email-domain allow-list + `email_verified`. Redacted diagnostics export
- **Engine** — shntool for 16-bit 44.1 kHz stereo, and `flac` sample offsets for every other layout (cuetools, flac, and ffmpeg are in the container). The native Go splitter is deferred; selecting it returns `400` ([#10](https://github.com/marcatos/cuearr/issues/10))
- **Persistence** — SQLite jobs + settings; UI settings apply at runtime (watcher restart when watch dirs change); [job fingerprint](fingerprint.md) includes the full image content hash. [Backup, restore, and migrations](sqlite-backup.md)
- **Packaging** — binary releases, Docker/Compose, Helm, Proxmox LXC script, Unraid template (verified on Unraid 7.4.0 Pro with Docker, see [the live check](unraid-plex-live-2026-12-11.md))

## Multi-disc box sets

Discs in one folder with one CUE sheet (`REM DISCNUMBER` per `FILE`) and discs in sibling folders (`CD1/`, `CD2/`, `Disc 2`, `CD 2 of 3`, each with its own CUE) both end up in **one** album folder, `Artist - Album (Year)`, with `1-01 - …`, `2-01 - …` file names and `DISCNUMBER` / `DISCTOTAL` / `TRACKTOTAL` tags. Each sibling disc is its own job: it joins the folder and replaces only its own tracks, so a re-rip of disc 1 never touches disc 2. A trailing disc marker in the album title (`Album (CD2)`) is dropped from the `ALBUM` tag so Lidarr and media servers see one album. Two discs whose sheets disagree on the disc total are refused instead of mixed. With Lidarr, each disc triggers its own import scan; Lidarr imports the tracks it can match and the next disc joins whatever is still in the folder. Details: [corpus policies](corpus-policies.md).

## Bit-exact verification

Before any track is published, every split is checked twice: the CUE timing (track count, duration, sample count) and the audio itself. The split tracks are decoded and their PCM, joined in order, must hash (SHA-256) to the same value as the source image from track 1 `INDEX 01` to the end of the file. With `pregap=drop` the dropped hidden-track pregap is skipped in the source; with `pregap=keep` it is its own track and the proof starts at 00:00:00. WAV images are read directly; FLAC is decoded with the `flac` binary that is already required (`flac -d --force-raw-format`). A mismatch fails the job with `split output PCM does not match source image` before publish and counts in `cuearr_verify_pcm_mismatches_total`. A passing job log carries `pcm_verified=true … sha256=…`, and the album's `.cuearr-publication.json` records the same digest as `pcm_sha256` (plus `pcm_verified: [{source, pcm_sha256}]`, one entry per `FILE` image for multi-file sheets, where the single `pcm_sha256` field is left out).

## Sidecar artwork and rip logs (opt-in)

Off by default. With **Settings → Copy sidecar artwork and rip logs** (`copy_sidecar_assets`) on, Cuearr copies allow-listed files from the album's own source folder (unless artwork directories are enabled) into the published album folder: `cover`, `folder` and `front` `.jpg`/`.jpeg`/`.png` and `album.jpg`/`album.png` (case-insensitive, up to 25 MiB, JPEG or PNG signature required) and `*.log` / `*.accurip` rip logs (up to 5 MiB), at most 32 files. Symlinks, unselected directories, hidden dot-files, devices and FIFOs are skipped, as are `.cue`, audio, scripts and every other name. The copies are made in the job's staging folder and move into the album in the same atomic rename as the tracks, so the album appears with all of them or none. They are written `0644`, never overwrite a track or `.cuearr-publication.json`, and are listed in the job log (`sidecar files copied:` / `sidecar skipped: name (reason)`) and in the manifest's `sidecars` field. A skipped file never fails the job, and the source folder is not changed.

With **Include artwork directories** enabled as well, recognized artwork folders are copied under their original relative paths, subject to the same file count and size caps. Use `cuearr check --artwork-dirs <album-folder>` to preview this option.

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

## Signed webhooks

Set `webhook_secret` in Settings to sign every webhook with `X-Cuearr-Signature: sha256=HMAC-SHA256(secret, timestamp + "." + body)` (with `X-Cuearr-Timestamp` and `X-Cuearr-Delivery`). Verification snippets are in [docs/settings.md](settings.md#webhook-signing-webhook_secret).
