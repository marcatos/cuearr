# Media servers after import

After a verified split **and** a successful Lidarr import (`import_status = imported`), Cuearr can ask each configured media server to pick up the album. Every call is best effort: a server that is down, refuses the credentials or times out is logged and counted, and the job stays `completed` / `imported`. One server failing does not skip the others.

| Server | Call | Auth | Path rewrite |
|---|---|---|---|
| Plex | After a Lidarr import: `GET {plex_url}/library/sections/{plex_section}/refresh` (whole section, no `path`, see below). A job Lidarr did not import: `GET {plex_url}/library/sections/{plex_section}/refresh?path=…` | `X-Plex-Token` header | `plex_path_from` → `plex_path_to` (targeted scan only) |
| Jellyfin | After a Lidarr import: `POST {jellyfin_url}/Library/Refresh` (full library refresh, see below). A job Lidarr did not import: `POST /Library/Media/Updated` with `{"Updates":[{"Path":"…","UpdateType":"Created"}]}`, falling back to `POST /Library/Refresh` on 404/405 | `Authorization: MediaBrowser Token="<api key>"` header (API key from Dashboard → API Keys). Works with Jellyfin 12.4+, where `EnableLegacyAuthorization` defaults to off and the old `X-Emby-Token` header gets HTTP 401 | `jellyfin_path_from` → `jellyfin_path_to` |
| Navidrome | `GET {navidrome_url}/rest/startScan?u=…&t=md5(password+salt)&s=salt&v=1.16.1&c=cuearr&f=json` | Subsonic token auth; a fresh random salt per request, the password itself is never sent | none: Navidrome has no per-folder refresh, so this starts a library scan |

Why Plex and Jellyfin get a full refresh after a Lidarr import: Lidarr's `DownloadedAlbumsScan` moves the tracks out of the Cuearr output folder (`/out/<album>`) into Lidarr's own root folder, under a name Cuearr does not know. A targeted `/Library/Media/Updated` for the old folder makes Jellyfin scan an empty path and index nothing (seen live on Jellyfin 12.4.0), so Cuearr asks for `/Library/Refresh` instead. Plex has the same problem with `refresh?path=<old folder>`, so a Lidarr-imported job requests `/library/sections/{plex_section}/refresh` without a `path` query. The `plex refresh requested` log line carries `mode=section` or `mode=path` (Jellyfin logs `mode=library` or `mode=path`). Media servers are notified only after `import_status = imported`, so in practice Plex and Jellyfin always get the full refresh; `plex_path_from` / `plex_path_to` and `jellyfin_path_from` / `jellyfin_path_to` only apply to the targeted update.

Retries: Jellyfin and Navidrome retry twice (0.5 s, 1 s) after a network error or HTTP 5xx, like the webhook. HTTP 4xx and Subsonic errors (e.g. code 40, wrong credentials) are not retried.

Settings (web UI → Settings → Notifications, or `PUT /api/v1/settings`): `jellyfin_refresh_enabled`, `jellyfin_url`, `jellyfin_api_key`, `jellyfin_path_from`, `jellyfin_path_to`, `navidrome_refresh_enabled`, `navidrome_url`, `navidrome_username`, `navidrome_password`.

Test buttons: Settings has **Test Jellyfin connection** and **Test Navidrome connection** next to the Lidarr one. They test the *saved* values (save first), send one request without retries and show the result inline:
- `POST /api/v1/jellyfin/test` → `GET {jellyfin_url}/System/Info` with the `MediaBrowser Token` Authorization header (authenticated, so a wrong key fails with HTTP 401); success shows the server name and version.
- `POST /api/v1/navidrome/test` → `GET {navidrome_url}/rest/ping` with the same salted-token auth as `startScan`; a Subsonic error shows its code only (e.g. 40), never the username or password.
- Both return `{"ok":true,"message":…}` or `{"ok":false,"error":…}` with HTTP 200, and need the same authentication as every other `/api/v1` call.

Safety:
- URLs must be absolute `http`/`https` with a host, without embedded credentials, query or fragment; anything else is rejected on save with HTTP 400.
- `jellyfin_api_key` and `navidrome_password` are write-only: `GET /api/v1/settings` returns `jellyfin_api_key_set` / `navidrome_password_set`, a blank value on save keeps the stored secret, and diagnostics redact both. Transport errors are reported without the request URL, so the Subsonic token never reaches logs.
- Diagnostics list `media_servers.{plex,jellyfin,navidrome}` as `enabled` + host only.
- Metrics (when enabled): `cuearr_media_refresh_total{server,result}` with `result` = `ok`, `failed` or `skipped` (enabled but URL/credentials missing). Counters reset on restart.

Verified live on isolated instances (#44): Navidrome 0.65.0 and Jellyfin 12.4.0 with default settings (legacy authorization off), each after a real Lidarr import.
