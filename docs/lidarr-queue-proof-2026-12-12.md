# Lidarr queue poller live proof — 2026-12-12 (#43)

Isolated stack in a temporary LXC (CT 187 on pve03, `onboot=0`, destroyed with `pct destroy 187 --purge 1` afterwards). Production Lidarr, Plex and the soak host CT 184 were not touched.

## Stack

| Component | Version | Notes |
|---|---|---|
| Cuearr | `ghcr.io/marcatos/cuearr:v0.12.3` | downloads mounted at `/dl`, output at `/out` |
| Lidarr | 3.1.6.5079 (`lscr.io/linuxserver/lidarr`) | downloads at `/downloads`, library root `/library` |
| Transmission | `lscr.io/linuxserver/transmission` | real download client in Lidarr, category `lidarr` |

Cuearr settings: `lidarr_queue_poll_interval_sec=30`, `lidarr_import_enabled=true`, `lidarr_path_map=[{"from":"/dl","to":"/downloads"}]`. Lidarr and Cuearr see the downloads under different paths on purpose, so the reverse mapping is exercised. No webhook or Connect script was configured.

## Release

`Chris Zabriskie - Stunt Island (2011) [FLAC]`: one 2632 s FLAC image plus a 4-track CUE sheet (synthetic audio). A torrent was created from the folder and added to Transmission in `/downloads/lidarr`; Transmission verified it at 100 % and Lidarr's download-client check picked it up as a completed download for the monitored album.

## Timeline (seconds after the torrent was added)

| t | Lidarr queue | Cuearr |
|---|---|---|
| 60 | `completed` / `ok` / `importPending`, outputPath `/downloads/lidarr/Chris Zabriskie - Stunt Island (2011) [FLAC]` | – |
| 70 | `importFailed` / `warning`: "One or more tracks expected in this release were not imported or missing from the release", "Couldn't find similar album" | – |
| 80 | unchanged | poller maps `/downloads/...` to `/dl/...` and enqueues the folder; job `running` |
| 90 | unchanged | job `completed`, import `requested` (`DownloadedAlbumsScan` on `/out/Chris Zabriskie - Stunt Island (2011)`) |
| 100 | unchanged | import `imported` |

Lidarr then listed 4 track files for the album in `/library/Chris Zabriskie/` (01–04). The original image + CUE in the download folder were left untouched, so Transmission kept seeding.

## Counters after ~3 minutes

```
cuearr_lidarr_queue_poller_enabled 1
cuearr_lidarr_queue_polls_total 7
cuearr_lidarr_queue_poll_errors_total 0
cuearr_lidarr_queue_enqueued_total 1
cuearr_lidarr_queue_skipped_total{reason="already_enqueued"} 3
```

Diagnostics `lidarr_queue_poller`: `enabled=true, interval_sec=30, errors=0, enqueued=1`. One job in total: later polls saw the same queue item and skipped it as `already_enqueued`. No `WARN`/`ERROR` lines in the Cuearr log.

## Notes

- Lidarr keeps the original queue item in `importFailed` after Cuearr's split was imported; that is Lidarr's own state for the unsplit download. Cuearr deliberately never removes or changes queue items. Remove it from Lidarr's Activity page (keep the data if you want to keep seeding).
- `POST /api/v1/lidarr/test` returned 200 against Lidarr 3.1.6.5079. From the next release it also reports the Lidarr version (`"Lidarr accepted the API key (Lidarr 3.1.6.5079)."` plus a `version` field); verified live on the same stack with a build of `main`.
- `cuearr_lidarr_queue_polls_total` has no `result` label on purpose: failures are counted in `cuearr_lidarr_queue_poll_errors_total`, so successful polls are `polls_total - poll_errors_total` and existing dashboards keep working.
