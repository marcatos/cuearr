# Cuearr release smoke (Docker)

Use after a tagged release image exists on GHCR, or build locally from this repo.

## Prerequisites

- Docker Engine running
- Port `8787` free on the host
- For manual fixture generation on the host: `ffmpeg` (see [`scripts/generate_fixture.sh`](../scripts/generate_fixture.sh) or [`scripts/generate_fixture.ps1`](../scripts/generate_fixture.ps1))

## Automated smoke

GitHub Actions: **Docker smoke** workflow (`.github/workflows/docker-smoke.yml`), `workflow_dispatch` only.

Last run: [48550641879](https://github.com/marcatos/cuearr/actions/runs/48550641879) on 2026-12-10, conclusion **success**, commit `5baea9897b`, event `push` on `cursor/align-ci-docs-v051-ad0e` (the same job `workflow_dispatch` runs). Health was ok, one job reached `completed`, and `out/` held at least two FLACs. This was the first time the workflow ran on Actions. The prepare step makes `watch` and `out` writable by the image user (uid 1000).

## Manual checklist

Run from the repo root unless noted.

1. **Prepare compose env** — in `deploy/docker`, set bootstrap auth (API key required for job polling in CI; recommended locally):

   ```bash
   cd deploy/docker
   export CUEARR_INITIAL_PASSWORD='smoke-test-password'
   export CUEARR_API_KEY='smoke-test-api-key'
   mkdir -p watch out
   ```

2. **Start stack** — pull a release image or build from source:

   ```bash
   docker compose pull    # optional when using ghcr.io/marcatos/cuearr:latest
   docker compose up -d --build
   ```

   Expected: container `cuearr` running, port `8787` published.

3. **Health** — unauthenticated liveness:

   ```bash
   curl -fsS "http://127.0.0.1:8787/api/v1/health"
   ```

   Expected: HTTP **200**, JSON includes `"ok": true`, `"sqlite_ok": true`, and `"shntool_ok": true` inside the image.

   The image also declares a native `HEALTHCHECK`: every 30 s (10 s timeout, 30 s start period, 3 retries) Docker runs `cuearr healthcheck --config /etc/cuearr/cuearr.yaml`. The probe reads `http_addr` (or `CUEARR_HTTP_ADDR`), GETs `/api/v1/health` on loopback, and exits non-zero unless the answer is 200 with `"ok": true`. No curl or wget is installed. Check it with:

   ```bash
   docker inspect --format '{{.State.Health.Status}}' cuearr   # healthy
   ```

   The `docker-health` job in `ci.yml` builds the image on every push, runs it as `--user 99:100` with a `nobody:users` appdata directory (the Unraid layout), and waits for `healthy`.

4. **Drop fixture** — synthetic album (no copyrighted audio):

   ```bash
   bash ../../scripts/generate_fixture.sh ./watch/smoke_album
   ```

   Expected: `watch/smoke_album/album.cue` and `watch/smoke_album/album.flac` exist.

5. **Wait for job** — poll with API key header `X-Api-Key` (matches `CUEARR_API_KEY`):

   ```bash
   curl -fsS -H "X-Api-Key: $CUEARR_API_KEY" "http://127.0.0.1:8787/api/v1/jobs"
   ```

   Expected: HTTP **200**, JSON `"jobs"` array; at least one entry with `"status": "completed"`. On failure, entries may show `"status": "failed"` and `"error"`.

6. **Outputs** — split tracks under the bind-mounted out dir:

   ```bash
   ls -la out/
   ```

   Expected: album subdirectory with two `.flac` files (fixture defines two tracks).

7. **Teardown**:

   ```bash
   docker compose down
   ```

Tracked as [#14](https://github.com/marcatos/cuearr/issues/14).
