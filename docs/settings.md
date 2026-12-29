# Settings

These values are stored in the SQLite database and edited in the web UI. They are not Helm values or container environment variables. A container restart does not reset them. `CUEARR_INITIAL_PASSWORD` and `CUEARR_API_KEY` apply only when the database does not already have them.

| Setting | JSON field | Default | What it does |
|---|---|---|---|
| Watch directories | `watch_dirs` | `CUEARR_WATCH_DIRS` / YAML | Folders the watcher and startup scan read. `PUT /api/v1/settings` without `watch_dirs` (or with `null`) keeps the current list, or the `CUEARR_WATCH_DIRS` / YAML list when none is stored yet; an explicit `[]` clears it. |
| Max attempts | `max_retries` | 3 | Total attempts for one job, including the first. |
| Retry backoff | `retry_backoff_sec` | 15 | After a failed attempt the job cannot be claimed again until this many seconds have passed. Other jobs that are already eligible run first. The worker still runs one job at a time. |
| Min free space | `min_free_mb` | 256 | Refuse a split when the output volume has less than this many megabytes free. The job error names the configured minimum. |
| Trusted proxies | `trusted_proxies` | empty | CIDR list. Empty means the login lock uses the TCP address and ignores `X-Forwarded-For` and `X-Real-IP`. When the TCP peer is inside the list, the lock uses the rightmost untrusted address in `X-Forwarded-For`, or `X-Real-IP` when that header is the only one. A bare IP is stored as `/32` or `/128`. An invalid entry is rejected on save. |
| Metrics | `metrics_enabled` | off | `GET /api/v1/metrics` in Prometheus text. Counts jobs and import states in the newest 1000 rows, plus the sum and count of completed split durations. The route stays behind the normal login or `X-Api-Key` check. |
| Webhook URL | `webhook_url` | empty | POST a JSON notice when a job completes, fails terminally, or imports. Empty disables it. Delivery retries twice after a network error or HTTP 5xx. The payload has `event`, `job_id`, `status`, `import_status`, `output_dir`, `error`, and `at`. |
| Plex refresh | `plex_refresh_enabled` | off | After `imported`, GET `{plex_url}/library/sections/{plex_section}/refresh` (whole section: Lidarr already moved the tracks out of the published directory) with header `X-Plex-Token`. The token is not returned by the API. `plex_path_from` / `plex_path_to` rewrite the published directory into the path Plex sees; they only matter for the targeted `refresh?path=...` used for a job Lidarr did not import. |
| Jellyfin refresh | `jellyfin_refresh_enabled` | off | After a Lidarr import (`imported`), POST `{jellyfin_url}/Library/Refresh`, because Lidarr has moved the tracks out of the published folder. Auth is `Authorization: MediaBrowser Token="…"` (works with Jellyfin 12.4+, legacy authorization off). `jellyfin_path_from` / `jellyfin_path_to` rewrite the folder for a targeted `/Library/Media/Updated` (fallback `/Library/Refresh`) on jobs Lidarr did not import. `jellyfin_api_key` is write-only. See [media servers](media-servers.md). |
| Navidrome scan | `navidrome_refresh_enabled` | off | After `imported`, Subsonic `startScan` on `navidrome_url` with `navidrome_username` and token auth from `navidrome_password` (write-only). See [media servers](media-servers.md). |
| Copy sidecar assets | `copy_sidecar_assets` | off | Off by default; copies cover/folder artwork and rip logs into published album folders. Only the album's own source folder is read unless artwork directories are enabled. Allowlist, case-insensitive: `cover`, `folder`, `front` .jpg/.jpeg/.png and `album.jpg`/`album.png` (25 MiB each, must start with a JPEG or PNG signature), `*.log` and `*.accurip` (5 MiB each), at most 32 files. Symlinks, unselected directories, hidden dot-files, devices and FIFOs are skipped, as are `.cue`, audio and every other name. Copies are made in staging and move with the tracks in the same atomic rename; they are written `0644`, never overwrite a track or `.cuearr-publication.json`, and are listed in the job log (`sidecar files copied:`) and the manifest (`sidecars`). A skipped file is logged (`sidecar skipped: name (reason)`) and never fails the job. Like the other settings on this page it has no environment variable. |
| Include artwork directories | `copy_artwork_dirs` | off | Requires sidecar copying. Recursively copies JPEG/PNG, TIFF and PDF files from immediate Artwork, Art, Scans, Covers and Booklet directories (case-insensitive), with signatures checked and original relative paths preserved. Depth limited to four directory levels and the existing 32-file / 25 MiB per artwork file caps apply. Hidden files, symlinks, audio, scripts and other file types are skipped. |
| Keep pregap | `pregap` | `drop` | `keep` publishes the audio before the first `INDEX 01` as track 0, titled Pregap. `drop` leaves that audio out of the album. `INDEX 00` marks the gap; the split point is `INDEX 01`. |
| Lidarr command timeout | `lidarr_command_timeout_sec` | 600 | How long Cuearr waits for one `DownloadedAlbumsScan`, and how long it waits before a second scan of the same job. |
| Lidarr poll interval | `lidarr_poll_interval_sec` | 0 in a fresh database; the UI shows 300 when the field has never been saved | Safety-net poller. `0` turns it off. When it is on, it retries completed jobs whose import state is `none` or `failed`. |
| Lidarr queue poller | `lidarr_queue_poll_interval_sec` | 0 (off) | Reads Lidarr `GET /api/v1/queue` (all pages, unknown-artist items included) every N seconds; values 1–29 are raised to 30. Only items whose `trackedDownloadState` is `importPending`, `importBlocked` or `importFailed` are considered. `outputPath` is mapped back through the Lidarr path map (`to` → `from`); a path that does not exist locally is skipped as `unmapped`. A folder with a CUE+image album goes through the normal scanner, so it is enqueued once by fingerprint. Each cycle logs one `Lidarr queue poll finished` line; counters are in `/api/v1/metrics` (`cuearr_lidarr_queue_*`) and diagnostics (`lidarr_queue_poller`). A Lidarr error is counted and retried on the next cycle. Needs the Lidarr URL and API key. |

The Lidarr URL, API key, import switch, and path map (`/out=>/data/downloads/...`) are on the same page. The UI can test the saved URL and key. An API key sent as `X-Api-Key` does not need the `X-Cuearr-Request` header. A browser session does.

## Webhook signing (`webhook_secret`)

`webhook_secret` is optional and empty by default. The API accepts it but never returns it: GET `/api/v1/settings` reports only `webhook_secret_set`, and saving with the field blank keeps the stored value. Diagnostics, the support bundle and logs redact it.

When it is set, every webhook POST carries these headers:

| Header | Value |
| --- | --- |
| `X-Cuearr-Timestamp` | Unix seconds of this attempt |
| `X-Cuearr-Delivery` | random id, the same on every retry of one notice (sent even without a secret) |
| `X-Cuearr-Signature` | `sha256=` + hex HMAC-SHA256(secret, timestamp + "." + raw body) |

To verify a delivery, compute the HMAC over the exact bytes you received and compare in constant time. Reject timestamps more than about 5 minutes old, and drop repeated delivery ids:

```python
import hmac, hashlib, time
def verify(secret: bytes, ts: str, body: bytes, sig: str) -> bool:
    if abs(time.time() - int(ts)) > 300:
        return False
    want = "sha256=" + hmac.new(secret, ts.encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(want, sig)
```

```sh
printf '%s.%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | sed 's/^.* /sha256=/'
```

Delivery outcomes are counted in `cuearr_webhook_deliveries_total{event,result}` (`ok`, `retried_ok`, `failed`). `GET /api/v1/diagnostics` → `webhook.recent_failures` keeps the last 20 failures in memory (time, event, job id, delivery id, URL host, HTTP status, error class, attempts). It never keeps the URL path or query, and the list resets on restart.
