# Unraid Community Applications install check, 2026-12-12 (#42)

Fresh install of Cuearr **from the live Community Applications feed** on a throwaway Unraid VM. No production Unraid, Lidarr or Plex was touched. No key, password or token is recorded here.

## Setup

| Item | Value |
|---|---|
| Host | Temporary VM 185 `unraid-ca-test` on pve03 (`onboot=0`), destroyed with `qm destroy 185 --purge 1` afterwards |
| Unraid | **7.4.1** (official `unRAIDServer-7.4.1-x86_64.zip`, bz* checksums verified), Pro key, fresh flash |
| Array | One 32 GB thin data disk, XFS, no parity; Docker 29.8.2 with a 20 GB `docker.img` |
| Community Applications | Plugin `2026.11.22`, installed with `plugin install …/community.applications.plg` |
| Image | `ghcr.io/marcatos/cuearr:latest` → Cuearr **v0.12.2** |

## CA feed and template

- CA's `force_update` downloaded the live feed (5348 apps). The `Cuearr` entry is in **marcatos' Repository**: `ghcr.io/marcatos/cuearr:latest`, categories `MediaApp:Music` and `Tools:Utilities`, `ExtraParams=--user 99:100`, `TemplateURL` = the raw `main` URL of `deploy/unraid/cuearr.xml`.
- CA's own `createXML` action built the install template from the feed (not from a local copy of the XML). dockerMan's `xmlToCommand` turned it into: bridge network, `-p 8787:8787/tcp`, `/mnt/user/appdata/cuearr:/data`, `/mnt/user/music/cue-incoming:/watch`, `/mnt/user/music/cue-ready:/out`, `--user 99:100`. Only `CUEARR_INITIAL_PASSWORD` was filled in; every other field kept the CA default.

## Result

| Check | Result |
|---|---|
| Host folders | dockerMan created all three as `99:100` (`nobody:users`) |
| Container | Starts; `Config.User=99:100`; Docker health **healthy** within 50 s |
| Web UI | `GET /` 200 on port 8787; API answers 401 without credentials |
| Appdata | `cuearr.db` and `session.key` written in `/mnt/user/appdata/cuearr`, owned `99:100`, no permission errors |
| Split | A 6 s 44.1 kHz stereo FLAC with a two-track CUE, dropped in `/watch`, completed in 1.4 s: `01 - One.flac`, `02 - Two.flac` and `.cuearr-publication.json`, owned `nobody:users` (Lidarr not configured, so `import_status=skipped`) |
| Restart | After `docker restart Cuearr`: healthy again, `cuearr.db` and the completed job still present |
| Logs | No ERROR/WARN lines, no panic, no `permission denied` |

## Notes

- Installing through the browser **Apps → Install → Apply** goes through the same CA `createXML` and dockerMan `xmlToCommand` path. The check used those endpoints over HTTP and PHP rather than clicking the page.
