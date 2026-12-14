# Live Lidarr import of a grouped multi-disc box set — 2026-12-14 (B10 #1)

The last open B10 #1 item: a real Lidarr imports a box set that Cuearr grouped from two sibling disc folders (`CD1/`, `CD2/`, each with its own image + CUE). **Result: pass.** Lidarr imported all 26 tracks of both discs into one album. The run also found one Cuearr bug in how disc jobs report the import (details and fix below). Times are UTC, as Lidarr and Cuearr report them (CET = UTC+1).

## Stack

Temporary LXC **CT 188** `cuearr-mdproof` on pve03 (Debian 13, 4 cores, 4 GB, 16 GB on `fast-vm`, unprivileged, `nesting=1,keyctl=1`, `onboot=0`, description "TEMP cuearr …"), destroyed with `pct destroy 188 --purge 1` at the end. It had no host mounts: everything ran on local directories inside the CT. Production Lidarr (CT 136), Plex, Unraid, CT 184 and the soak host CT 187 were not touched.

| Component | Version | Mounts |
|---|---|---|
| Lidarr | 3.1.6.5079 (`lscr.io/linuxserver/lidarr`) | `/out` (Cuearr output, same path in both containers, so no path map), root folder `/library` |
| Cuearr | `ghcr.io/marcatos/cuearr:v0.13.0`, then the same image with the fixed binary (`v0.13.0-mdfix`, built from the fix below) | `/watch`, `/out` |

Cuearr settings: `watch_dirs=["/watch"]`, `out_dir=/out`, `engine=shntool`, Lidarr URL `http://lidarr:8686` + API key, `lidarr_import_enabled=true`; phase 2 also had the safety-net poller on (`lidarr_poll_interval_sec=60`). `POST /api/v1/lidarr/test` → `{"ok":true,"version":"3.1.6.5079"}`. No download client, indexer, webhook or Connect script.

Lidarr: artist Pink Floyd added with `monitor: none`, then only *The Wall* (release group `f2026101-945b-3d05-9ef4-aa718fc3feef`) monitored, with the 2×CD release `b13b64f6-85fc-3c1c-8aae-e5adb94d7181` (13 + 13 tracks) selected.

## Fixture

`Pink Floyd - The Wall (1979)/CD1/` and `/CD2/`, each with one FLAC image and one CUE (CRLF): `REM DATE 1979`, `REM DISCNUMBER 1|2`, `REM TOTALDISCS 2`, `PERFORMER "Pink Floyd"`, `TITLE "The Wall"` and the 13 MusicBrainz track titles of that disc, `INDEX 01` at the MusicBrainz track lengths (disc 1 2352.1 s, disc 2 2516.3 s). The audio is quiet synthetic pink noise from sox (16-bit/44.1 kHz stereo), so there is no copyrighted audio. The album folder was built outside `/watch` and moved in with one `mv`.

## Phase 1 — released v0.13.0

| Time (UTC) | Cuearr | Lidarr |
|---|---|---|
| 11:18:53 | disc 1 job `5d31a9c7` `completed`, tracks `1-01…1-13` published into `/out/Pink Floyd - The Wall (1979)`, import requested | command 9 `DownloadedAlbumsScan` on that folder → `unsuccessful` "Failed to import" (Manual Import shows each file rejected with **"Has missing tracks"**) |
| 11:19:10 | disc 2 job `abe5276d` `completed`; disc 1 kept (hard links), folder now `1-01…1-13` + `2-01…2-13`, import requested | command 10 → `successful` "Importing 26 tracks" |

Lidarr afterwards: album statistics `trackFileCount 26 / trackCount 26, percentOfTracks 100`, track files on medium 1: 13, medium 2: 13; history 26 × `trackFileImported`, `droppedPath` `/out/Pink Floyd - The Wall (1979)/…`, `importedPath` `/library/Pink Floyd/…`; queue empty. Lidarr matched it to the 2×CD release `f6108f99-488a-3498-98eb-b037af8268d8` (another 13 + 13 edition of the same album) and moved the files out, so Cuearr's output folder was removed by Lidarr. Imported tags (`metaflac`): `2-01 - Hey You.flac` → `ALBUM=The Wall`, `TRACKNUMBER=1`, `TRACKTOTAL=13`, `DISCNUMBER=2`, `DISCTOTAL=2`, `TOTALDISCS=2`; the disc 1 files carry `DISCNUMBER=1`, `DISCTOTAL=2`.

**Bug found:** the disc 1 job stayed `import_status=failed`, `lidarr command 9 unsuccessful: Failed to import`, although Lidarr imported its 13 tracks 17 s later with disc 2. With the safety-net poller on, that job would have been sent to Lidarr again on every cycle, for a folder Lidarr had already emptied. Lidarr refuses a single disc of a multi-disc release ("Has missing tracks"), so asking it to import the folder before the last disc is published can only fail.

**Re-rip of disc 1 after the import (v0.13.0):** a new disc 1 image was dropped in `CD1/`. Cuearr published a folder with only disc 1 (the old one was gone), requested an import, and Lidarr command 13 failed with "Failed to import". Lidarr's library was unchanged (disc 2 left alone, old disc 1 kept). The new job was marked `failed`.

## Fix

`internal/app/import.go` (tests in `internal/app/import_discgroup_test.go`):

- An **automatic** import request (after a split, the safety-net poller, publication recovery) for a grouped album folder whose `.cuearr-publication.json` has `disc_total ≥ 2` but not every disc yet is **skipped**, with `import_error` "waiting for disc 2 of 2: Lidarr rejects a partial album, so the import is requested when the last disc is published". `skipped` is not retried by the poller, and a failed import of a partial folder is no longer re-sent either.
- When the import of a **complete** group succeeds, the other disc jobs the manifest lists (same output folder, `completed`, import `none`/`skipped`/`failed`) are set to `imported`, so every disc of the box set shows the import that actually happened. The manifest is read before Lidarr moves the folder.
- A **manual** request (`POST /api/v1/jobs/{id}/import`, **Retry Lidarr import**) still always goes to Lidarr.

## Phase 2 — fixed binary (`v0.13.0-mdfix`), fresh Cuearr database, the album's 26 Lidarr track files deleted first

| Step | Cuearr | Lidarr |
|---|---|---|
| Same fixture dropped in (11:24:56) | disc 1 job `8a3146e9` `skipped` "waiting for disc 2 of 2…", no command sent | – |
| 11:25:06 | disc 2 job `73e5cbac` `imported`; log `sibling disc imported with album folder` → `8a3146e9` `imported` | one command (25), `successful` "Importing 26 tracks"; statistics 26/26, medium 1: 13, medium 2: 13 |
| Re-rip disc 1 after the import, import on | job `25e7aec9` `skipped` "waiting for disc 2 of 2…"; folder holds disc 1 only, manifest `disc_total 2`, `discs [1]` | no command over the next 75 s, poller on; library files (inode + mtime) unchanged |
| Import off; re-rip disc 2 | job `590c097c`; folder holds both discs again (disc 1 from `25e7aec9` kept) | – |
| Re-rip disc 1 again | job `e2eb808f`; manifest `discs`: 1 → `e2eb808f`, 2 → `590c097c`; **the 13 disc 2 files keep the same inodes and SHA-256**, all 13 disc 1 files are new; `2-06 - Comfortably Numb.flac` tags `DISCNUMBER=2 DISCTOTAL=2 TRACKTOTAL=13` | – |
| Import on; **Retry Lidarr import** on `e2eb808f` | `imported`; sibling `590c097c` set to `imported` | command 32 `successful` "Importing 26 tracks"; the 26 existing files replaced (history: 26 × `trackFileImported` at 11:28, size on disk 185.1 MB → 216.7 MB because of the louder re-rip noise), still 26/26 on one album |

No `WARN`/`ERROR` lines in the Cuearr log for phase 2. Lidarr logged `UpgradeMediaFileService: Existing track file missing from disk` warnings while it replaced the album; that is Lidarr's own upgrade bookkeeping, and the final state was 26 files on disk.

## What operators should know

- Lidarr imports a multi-disc album only when one folder holds every disc. Cuearr now waits for the last disc before asking. If the discs arrive far apart, the first ones stay `skipped` ("waiting for disc …") until the last one is published, then all of them show `imported`.
- **Re-ripping one disc after Lidarr has imported the album:** Lidarr moved the earlier discs out of the output folder, so the folder holds only the new disc, and Cuearr leaves it `skipped`. Either re-drop the other discs too (as above) or import the folder from Lidarr's **Wanted → Manual Import**. **Retry Lidarr import** sends the folder anyway, and Lidarr will refuse it with "Has missing tracks".
- A superseded disc job (an older rip of a disc that was ripped again) keeps its last import state. The current job for each disc is the one in the manifest's `discs`.
