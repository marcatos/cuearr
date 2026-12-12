# 10-minute onboarding (beta)

First path for a new user: run **Cuearr v0.12.2** in Docker, drop a synthetic album in the watch folder, and confirm verified tracks in `out`. No Lidarr required for this smoke test. Lidarr comes after, in the [demo path](lidarr-plex-demo.md).

## Prerequisites

- Docker with Compose
- About 10 minutes
- A clone of this repo (the commands below use `deploy/docker` and `scripts/`)

## 1. Start Cuearr with watch + out dirs

From the repo root, use the published image (`ghcr.io/marcatos/cuearr:latest`, which tracks the newest release; today that is v0.12.2):

```bash
cd deploy/docker
export CUEARR_INITIAL_PASSWORD='choose-a-strong-password'
docker compose pull
docker compose up -d
```

To run the checkout you have instead of the published image, replace those two commands with `docker compose up -d --build`.

Compose defaults (no extra env needed):

| Host (`deploy/docker`) | Container | Purpose |
|------------------------|-----------|---------|
| `./watch` | `/watch` | Drop image + `.cue` here |
| `./out` | `/out` | Per-track FLACs appear here |
| `cuearr-data` volume | `/data` | Queue + settings |

Override mounts with `CUEARR_WATCH_DIR` / `CUEARR_OUT_DIR` if your layout differs.

Open **http://\<host\>:8787** and log in with the password you set.

## 2. Confirm split tools in the container

The published image ships **shntool**, **cuetools**, and **flac**. Sanity check:

```bash
docker compose exec cuearr sh -c 'command -v shntool && command -v metaflac && shntool --version'
```

If any command is missing, rebuild from this repo or pull a current tag from [GHCR](https://github.com/marcatos/cuearr/pkgs/container/cuearr).

## 3. Generate a synthetic album and drop it in watch

Back at the **repo root** (the previous step left you in `deploy/docker`), create a copyright-free fixture. The host needs `ffmpeg` or `sox`, plus `flac`:

```bash
cd ../..
bash scripts/generate_fixture.sh
# default output: testdata/e2e_album/ (album.flac + album.cue, two 3-second tracks)
cp -r testdata/e2e_album deploy/docker/watch/
```

On Windows, use `pwsh scripts/generate_fixture.ps1` and copy the folder into `deploy\docker\watch\`.

## 4. What to expect

1. UI **Queue** — the job moves `queued` → `running` → `publishing` → **`completed`**. `completed` means the split was verified (two tracks for this fixture), not merely that shntool exited 0.
2. Host **`deploy/docker/out/Cuearr Test - Fixture Album/`** — two `.flac` files, `01 - Track One.flac` and `02 - Track Two.flac`. The fixture has no date, so the folder has no year.
3. **History / logs** — empty error text. If the job is `failed`, the log names a missing tool or a bad CUE/image pair. See [troubleshooting](troubleshooting.md).

This is the same FLAC fixture CI splits ([compatibility matrix](compatibility-matrix.md)). A PCM WAV fixture exists for CI (`scripts/generate_fixture.sh testdata/e2e_album_wav wav`); the Docker steps above use FLAC.

## 5. Next: Lidarr

When that job is `completed` and the two FLACs are in `out/`, wire Lidarr:

**[Lidarr / Plex demo path](lidarr-plex-demo.md)** — folder layout, webhook URL, API key, custom script, and the optional Lidarr import (Path C). CI checks the webhook and the import-request payload. It does not run your Lidarr or Plex. The Plex step is [documented](plex-after-import.md), not automated.

For other installers (Unraid, Helm, binary), see the [README](../README.md#homelab-install-paths). Unraid has a template, checked on Unraid 7.4.0 Pro on 2026-12-11 ([live check](unraid-plex-live-2026-12-11.md)).
