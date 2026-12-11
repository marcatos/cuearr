# Checkpoint — 2026-12-11

This is the 90-day look at [the September strategy](product-strategy-2026-09-10.md). The original test was five people still running Cuearr and able to name an advantage. That has not happened. No beta announcement has been posted. The project is a working homelab utility, not a cohort yet.

## What is true

- Current release line is v0.8.x. v0.7.0 splits a CUE sheet that names several audio files into one `Artist - Album (Year)` folder. A two-file album was split with shntool on the test machine and in CI.
- v0.8.0 reads UTF-8 (with or without a BOM), Shift-JIS, and Windows-1252, encodes a one-track file with flac, and rejects APE and WavPack before a split.
- Lidarr Path C was imported once against Lidarr 3.1.6.5079 and then removed ([proof](lidarr-pathc-proof-2026-12-10.md)). Plex was not scanned. The only music libraries are the live ones ([Plex after import](plex-after-import.md)).
- SQLite backup, restore, and schema version 1 are in [the backup note](sqlite-backup.md). Corpus rules are in [corpus policies](corpus-policies.md).
- The web UI locks login after eight failures from the same TCP address, sets an HttpOnly SameSite cookie, and refuses cookie-authenticated writes that omit `X-Cuearr-Request`. `GET /api/v1/health` stays public. The container user is uid 1000. See [reverse proxy](reverse-proxy.md).

## Still open

| Issue | State |
|---|---|
| [#28](https://github.com/marcatos/cuearr/issues/28) | Policies and backup are shipped. Pregap is excluded from track length rather than published as a hidden track. |
| [#29](https://github.com/marcatos/cuearr/issues/29) | Unraid template only. No Unraid host was available to verify it. |
| [#10](https://github.com/marcatos/cuearr/issues/10) | Native splitter stays deferred. |

## Decision

Keep the utility. Post [the beta draft](beta-announcement.md) when the owner wants testers. Do not add installers or a native engine until someone reports that the current shntool path blocks them. The next useful proof is a Plex library that is not the live music root.
