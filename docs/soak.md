# Soak test (v1.0 gate)

Issue [#39](https://github.com/marcatos/cuearr/issues/39) requires a soak with zero false `completed`, zero damaged originals and zero stuck `running`/`publishing` jobs after restarts before any `v1.*` tag. There are two parts: the in-process harness, which runs in CI on every push, and the 7-day run on a test host.

## In-process harness (`internal/soak`)

Each synthetic album (WAV image + 2-track CUE, unique fingerprint) goes through the production code path: `ScanDir` → SQLite queue → `JobRunner.RunJob` (preflight, shntool split, verification, tags, staged publish). Around that loop the harness:

| Every | Action | Checked |
|---|---|---|
| album | hash the image before and after | original unchanged (`DamagedOriginals`) |
| album | count published FLACs (non-empty, 2 tracks) | no false `completed` |
| `RestartEvery` albums | claim a job, close the store as a crash would, reopen (migrations), `RecoverRunning` | nothing left `running` or `publishing` |
| `BackupEvery` albums | hot `Backup` (`VACUUM INTO`), `RestoreFile`, open the copy | same job count as the live store |
| `SampleEvery` albums | after GC: goroutines, heap, open fds (`/proc/self/fd`), DB + WAL size, job count | drift limits below |

Gate (`Report.GateError`): no failed album, no false completed, no damaged original, no stuck job, goroutines +≤10, open fds +≤10 and live heap +≤64 MiB between the first and last sample. The database grows by one row per album; its size is reported, not gated.

Fast mode (6 albums, 3 restarts, 2 backup/restore cycles, ~7 s) is `TestSoak` in the normal test suite, so CI's `go test ./...` runs it with `CUEARR_REQUIRE_SHNTOOL=1`.

## Running it longer

```bash
scripts/soak.sh            # fast mode
scripts/soak.sh 2h         # quick confidence run
scripts/soak.sh 168h /srv/cuearr-soak   # 7-day v1.0 run, keeps the work dir
```

The script needs Go, shntool, flac, metaflac and ffmpeg, runs `TestSoak` with `CUEARR_SOAK_DURATION`, and writes `soak-reports/soak-<UTC>.md` (ignored by git). Long runs restart every 10 albums, back up every 50 and sample every 25. Run it under `tmux` or a systemd unit; the report is written when it ends.

## 7-day run with the published image

The harness proves the code path; the release gate also needs the real container. On a **test** host only (never the production Unraid array, Lidarr or Plex):

1. Run `ghcr.io/marcatos/cuearr:<candidate>` with `--user 99:100`, `/data`, `/watch`, `/out` as in `deploy/unraid/cuearr.xml`, pointed at a Lidarr **test** instance.
2. Drop synthetic albums into `/watch` on a timer (`scripts/generate_fixture.sh` with a unique title per album) and send the Lidarr Connect test webhook now and then.
3. Once a day: `docker restart`, once mid-split `docker kill` + start, and `cuearr backup` followed by `cuearr restore` into a scratch directory.
4. At the end record in `docs/soak-<date>.md`: image digest, host, start/end (Europe/Rome), albums, restarts, failures, false completed (job `completed` but tracks missing or unverifiable), damaged originals, jobs left `running`/`publishing` after each restart, and the attached harness report.

`docs/releasing.md` makes both reports a precondition for a `v1.*` tag.
