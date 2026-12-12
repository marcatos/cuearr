# Media servers after import

After a verified split **and** a successful Lidarr import (`import_status = imported`), Cuearr can ask each configured media server to pick up the album. Every call is best effort: a server that is down, refuses the credentials or times out is logged and counted, and the job stays `completed` / `imported`. One server failing does not skip the others.

| Server | Call | Auth | Path rewrite |
|---|---|---|---|
| Plex | `GET {plex_url}/library/sections/{plex_section}/refresh?path=…` | `X-Plex-Token` header | `plex_path_from` → `plex_path_to` |
| Jellyfin | `POST {jellyfin_url}/Library/Media/Updated` with `{"Updates":[{"Path":"…","UpdateType":"Created"}]}`; when that returns 404/405 (or no path), `POST /Library/Refresh` | `X-Emby-Token` header (API key from Dashboard → API Keys) | `jellyfin_path_from` → `jellyfin_path_to` |
| Navidrome | `GET {navidrome_url}/rest/startScan?u=…&t=md5(password+salt)&s=salt&v=1.16.1&c=cuearr&f=json` | Subsonic token auth; a fresh random salt per request, the password itself is never sent | none: Navidrome has no per-folder refresh, so this starts a library scan |

Retries: Jellyfin and Navidrome retry twice (0.5 s, 1 s) after a network error or HTTP 5xx, like the webhook. HTTP 4xx and Subsonic errors (e.g. code 40, wrong credentials) are not retried.

Settings (web UI → Settings → Notifications, or `PUT /api/v1/settings`): `jellyfin_refresh_enabled`, `jellyfin_url`, `jellyfin_api_key`, `jellyfin_path_from`, `jellyfin_path_to`, `navidrome_refresh_enabled`, `navidrome_url`, `navidrome_username`, `navidrome_password`.

Safety:
- URLs must be absolute `http`/`https` with a host, without embedded credentials, query or fragment; anything else is rejected on save with HTTP 400.
- `jellyfin_api_key` and `navidrome_password` are write-only: `GET /api/v1/settings` returns `jellyfin_api_key_set` / `navidrome_password_set`, a blank value on save keeps the stored secret, and diagnostics redact both. Transport errors are reported without the request URL, so the Subsonic token never reaches logs.
- Diagnostics list `media_servers.{plex,jellyfin,navidrome}` as `enabled` + host only.
- Metrics (when enabled): `cuearr_media_refresh_total{server,result}` with `result` = `ok`, `failed` or `skipped` (enabled but URL/credentials missing). Counters reset on restart.

Not yet verified live: Jellyfin and Navidrome were tested against fake servers only. Record one live check per server on an isolated instance before calling #44 done.
