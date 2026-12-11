# Lidarr / Plex demo path (controlled scenario)

One homelab-shaped layout and two ways to trigger Cuearr. This document separates what **verified** in repo tests/CI from what is **assumed** until you run it on your stack.

## Folder layout (Docker Compose reference)

Use [`deploy/docker`](../deploy/docker) with bind mounts:

| Host (under `deploy/docker`) | Container | Role |
|------------------------------|-----------|------|
| `./watch` | `/watch` | Drop image + `.cue` (watch path) **or** point Lidarr staging here |
| `./out` | `/out` | Per-track FLACs (`out_dir/<album-subdir>/…`) |
| `cuearr-data` volume | `/data` | SQLite queue + settings |

Set bootstrap auth before `docker compose up`:

```bash
export CUEARR_INITIAL_PASSWORD='choose-a-strong-password'
export CUEARR_API_KEY='your-api-key'
```

For a **Lidarr-triggered** demo, map the same host paths Lidarr uses for a release folder (image + `.cue` in one directory). Cuearr must see that directory on disk when the hook fires.

## Path A — Lidarr Connect webhook (recommended in UI)

1. Cuearr running and reachable from Lidarr (e.g. `http://cuearr:8787` on the Docker network).
2. Lidarr → **Settings → Connect** → **Webhook**
   - **URL:** `http://<cuearr-host>:8787/api/v1/hooks/lidarr`
   - **Header:** `X-Api-Key: <CUEARR_API_KEY>`
   - **Triggers:** On Download and/or On Import (your choice)
3. When Lidarr fires the webhook, Cuearr parses the JSON body, takes the first matching path key, reduces file paths to the **album directory**, and enqueues detect/split on that directory.

Path keys (first match): `path`, `DownloadPath`, `DownloadFolder`, `lidarr_trackfile_path`, `lidarr_release_path`, `Lidarr_AddedTrackPaths` (first entry), `trackFiles[0].path`, then the same under `environment` / `env`. Implementation: [`internal/adapters/http/lidarr.go`](../internal/adapters/http/lidarr.go).

**Verified:** HTTP handler accepts a Connect-shaped payload (`environment.DownloadPath`), returns `201` + `job_id` / `created` — see `TestHandleLidarrHook` in [`lidarr_test.go`](../internal/adapters/http/lidarr_test.go). Path extraction cases are covered in `TestExtractLidarrScanPath`.

**Assumed (not run in B1):** A live Lidarr instance sends the expected fields for your download client, the release still contains image + `.cue` at hook time, and Lidarr successfully imports files from `/out` (or your mapped output path).

## Path B — Custom script (same API)

[`scripts/lidarr-custom-script.sh`](../scripts/lidarr-custom-script.sh) runs inside Lidarr’s custom-script hook:

```bash
export CUEARR_URL='http://cuearr:8787'
export CUEARR_API_KEY='your-api-key'
# Lidarr sets Lidarr_AddedTrackPaths, lidarr_trackfile_path, or lidarr_release_path
/path/to/lidarr-custom-script.sh
```

The script picks a path from Lidarr env vars (or `$1`), builds `{"path":"<path>"}`, and `POST`s to `/api/v1/hooks/lidarr` with `X-Api-Key`.

**Verified:** Script behavior matches the webhook handler’s top-level `path` key (same `extractLidarrScanPath` logic).

**Assumed:** Lidarr executes the script with the env vars you expect on On Import / Download.

## Path C — Cuearr requests Lidarr import

This extends Path A or B: after Cuearr has verified and published every output FLAC, it can ask Lidarr to scan that completed album directory.

> **Avoid dual processing:** do not point Cuearr `watch_dirs` at a Lidarr download or incomplete directory that Lidarr is also importing from. Running both processors against one download directory can race on the same files. Prefer a separate Cuearr `out_dir` (for example, `/out`) and configure Lidarr to import the completed split output from that mapped path.

1. In Cuearr **Settings**, set the Lidarr URL and API key, then enable **Request Lidarr import after split**.
2. If Cuearr and Lidarr see different paths, add path-map rules such as `/out=>/downloads/cuearr`. The first matching prefix is applied.
3. Optionally set the import poll interval. The safety-net poller retries eligible completed jobs whose import state is `none` or `failed`. **Lidarr command timeout** (default 10 minutes) is how long Cuearr waits for one `DownloadedAlbumsScan`, and how long it waits before a second scan of the same job.
4. Trigger the album through Path A, Path B, or the watch folder. Cuearr sends Lidarr `POST /api/v1/command` with `{"name":"DownloadedAlbumsScan","path":"<mapped-output-dir>"}`.

Split and import have separate states. Cuearr waits until Lidarr's command reaches a terminal state. A rejected or unavailable request records `import_status=failed` and the sanitized error, while the verified split remains `status=completed` and its FLACs remain published. **Retry Lidarr import** is available when the import status is `none`, `failed`, or `skipped`. `imported` is terminal.

**Verified in automated tests:** command payload/path mapping, API-key redaction, import-state transitions, manual request, retry polling, and preservation of completed split status on import failure.

**Live check (2026-12-10):** [Path C proof](lidarr-pathc-proof-2026-12-10.md) against Lidarr 3.1.6.5079. The download folder must be named `Artist - Album (Year)` or Lidarr parses the leaf as an unknown artist. With that name, a monitored album, and matching tags, the command completed `successful` and Cuearr recorded `imported`. The temporary artist was then deleted.

## Expected Cuearr output

After a successful job (watch or hook):

- Non–in-place jobs write one leaf folder, `Artist - Album` or `Artist - Album (Year)`, with one `.flac` per CUE track named `NN - Title.flac` (or `D-NN - Title.flac` when the CUE has `REM DISCNUMBER`). See [corpus policies](corpus-policies.md).
- Jobs reach `completed` only after split verification (track count, decode, duration tolerance, CUE-derived tags) — see [`internal/app/verify.go`](../internal/app/verify.go) and E2E in [`e2e_split_test.go`](../internal/app/e2e_split_test.go).

**Manual check without Lidarr:** follow [Docker smoke](docker-smoke.md) (watch drop → two FLACs under `out/`).

## Plex Music

Plex is not called by Cuearr and is not exercised in CI. After Lidarr has imported the album into a folder a Plex music library already scans, a library scan shows the tracks. The expected steps, and why a live scan was not run against the shared music root, are in [Plex after import](plex-after-import.md).

## Quick webhook smoke (no Lidarr binary)

With Cuearr up and a synthetic album at `/watch/demo_album` (generate via [`scripts/generate_fixture.sh`](../scripts/generate_fixture.sh)):

```bash
curl -fsS -X POST "http://127.0.0.1:8787/api/v1/hooks/lidarr" \
  -H "X-Api-Key: $CUEARR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"path":"/watch/demo_album"}'
```

Poll `GET /api/v1/jobs` until `completed`, then inspect `out/`. This exercises the same code path as the custom script.

Tracked: [#17](https://github.com/marcatos/cuearr/issues/17). Verified cases only: [compatibility matrix](compatibility-matrix.md).
