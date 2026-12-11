# Settings

These values are stored in the SQLite database and edited in the web UI. They are not Helm values or container environment variables. A container restart does not reset them. `CUEARR_INITIAL_PASSWORD` and `CUEARR_API_KEY` apply only when the database does not already have them.

| Setting | JSON field | Default | What it does |
|---|---|---|---|
| Max attempts | `max_retries` | 3 | Total attempts for one job, including the first. |
| Retry backoff | `retry_backoff_sec` | 15 | After a failed attempt the job cannot be claimed again until this many seconds have passed. Other jobs that are already eligible run first. The worker still runs one job at a time. |
| Min free space | `min_free_mb` | 256 | Refuse a split when the output volume has less than this many megabytes free. The job error names the configured minimum. |
| Trusted proxies | `trusted_proxies` | empty | CIDR list. Empty means the login lock uses the TCP address and ignores `X-Forwarded-For` and `X-Real-IP`. When the TCP peer is inside the list, the lock uses the rightmost untrusted address in `X-Forwarded-For`, or `X-Real-IP` when that header is the only one. A bare IP is stored as `/32` or `/128`. An invalid entry is rejected on save. |
| Metrics | `metrics_enabled` | off | `GET /api/v1/metrics` in Prometheus text. Counts jobs and import states in the newest 1000 rows, plus the sum and count of completed split durations. The route stays behind the normal login or `X-Api-Key` check. |
| Webhook URL | `webhook_url` | empty | POST a JSON notice when a job completes, fails terminally, or imports. Empty disables it. Delivery retries twice after a network error or HTTP 5xx. The payload has `event`, `job_id`, `status`, `import_status`, `output_dir`, `error`, and `at`. |
| Plex refresh | `plex_refresh_enabled` | off | After `imported`, GET `{plex_url}/library/sections/{plex_section}/refresh?path=...` with header `X-Plex-Token`. The token is not returned by the API. `plex_path_from` / `plex_path_to` rewrite the published directory into the path Plex sees. |
| Keep pregap | `pregap` | `drop` | `keep` publishes the audio before the first `INDEX 01` as track 0, titled Pregap. `drop` leaves that audio out of the album. `INDEX 00` marks the gap; the split point is `INDEX 01`. |
| Lidarr command timeout | `lidarr_command_timeout_sec` | 600 | How long Cuearr waits for one `DownloadedAlbumsScan`, and how long it waits before a second scan of the same job. |
| Lidarr poll interval | `lidarr_poll_interval_sec` | 0 in a fresh database; the UI shows 300 when the field has never been saved | Safety-net poller. `0` turns it off. When it is on, it retries completed jobs whose import state is `none` or `failed`. |
| Lidarr queue poller | `lidarr_queue_poll_interval_sec` | 0 (off) | Reads Lidarr `GET /api/v1/queue` (all pages, unknown-artist items included) every N seconds; values 1–29 are raised to 30. Only items whose `trackedDownloadState` is `importPending`, `importBlocked` or `importFailed` are considered. `outputPath` is mapped back through the Lidarr path map (`to` → `from`); a path that does not exist locally is skipped as `unmapped`. A folder with a CUE+image album goes through the normal scanner, so it is enqueued once by fingerprint. Each cycle logs one `Lidarr queue poll finished` line; counters are in `/api/v1/metrics` (`cuearr_lidarr_queue_*`) and diagnostics (`lidarr_queue_poller`). A Lidarr error is counted and retried on the next cycle. Needs the Lidarr URL and API key. |

The Lidarr URL, API key, import switch, and path map (`/out=>/data/downloads/...`) are on the same page. The UI can test the saved URL and key. An API key sent as `X-Api-Key` does not need the `X-Cuearr-Request` header. A browser session does.
