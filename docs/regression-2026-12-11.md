# Regression on main, 2026-12-11

Live checks on CT184 (`10.100.30.184`) after the consolidation merge. The Lidarr library was the existing one on CT136. Nothing else in that library was changed. The temporary artist was deleted with its files. The artist count was **7725** before the add and **7725** after the delete.

## Path C

Image `cuearr:consolidate`, built from `e4537a2` (the command-timeout merge). `cuearr version` printed `dev` because that build did not pass a version argument. Health was ok, login returned 200, and the LAN UI returned 200. The stored password was not changed.

Chris Zabriskie (MusicBrainz `cd661c5c-c9ce-42ff-83f8-7b1dd1515d64`) was not in the library. Added as artist 7731 with quality profile 1, metadata profile 1, root `/data/media/music`, `addOptions.monitor=none`, `searchForMissingAlbums=false`. Only Stunt Island (album 65440, release `dcee23d7-818d-425f-906f-a1615e57c6d3`) was monitored.

The watch folder received 2632 seconds of silence as FLAC plus a CUE with the four MusicBrainz titles and indexes `00:00:00`, `13:13:00`, `21:43:00`, `35:55:00`. Job `2efdde75-50fb-4efb-9e0d-aa2b9b9046dc` completed and imported. The Lidarr command was `327778`, result `successful`, and the wait used the new 10 minute timeout (`timeout: 10m0s` in the log; the command itself finished in about 2 seconds). Four track files, 100% of the album, names `01 - Take Off and Shoot a Zero.flac` through `04 - Pick Up a Convict on Alcatraz.flac`.

`DELETE /api/v1/artist/7731?deleteFiles=true` returned 200. The count returned to 7725. No `*zabriskie*` directory remained under `/data/media/music`. The watch folder and the published folder under `/data/downloads/cuearr-test` were removed.

## WavPack through the watcher

On the same image, before the hi-res run. A two-track WavPack album, performer `Cuearr WavPack Proof`, was dropped in the real watch folder. Job `b4a11d7c-7a13-43ac-ab5f-62dc26ef0879` decoded it to FLAC, split two tracks, and published `01 - First.flac` and `02 - Second.flac`. Lidarr command `327785` finished `unsuccessful` / `Failed to import` because that artist was not added. No decoded file remained. The artist count stayed 7725. The watch folder and the published folder were removed.

## One-hour 24-bit / 96 kHz WAV

Image `cuearr:wavpcm`, `cuearr version` `62ae18c`. Login 200. Password unchanged.

The input was mono, 24-bit, 96 kHz, WAVE_FORMAT_EXTENSIBLE, 3600 seconds of low-level noise, 1,036,800,102 bytes. Cuearr rewrote it to a format-1 PCM WAV (1,036,800,000 data bytes) and shntool split it. The duration check then failed the job: track 1 was **18m22.5s**, the CUE asked for **30m0s**. Three attempts, then the job stayed failed. Staging was empty afterwards. Peak staging size during the attempts was **1,492,200,686 bytes**. Container RSS stayed about **8–11 MiB** of the 2 GiB limit.

A second album, 16-bit 44.1 kHz, was queued while the hour job was running. Its split started only after the hour job had used its three attempts. That split completed. Its Lidarr import failed as an unknown artist. The count stayed 7725. Both albums' files were removed.

Separate shntool checks on the same image, outside the watch folder, showed why the duration check fired. A 16-bit 44.1 kHz file split on the CUE index (2.00s and 2.00s). A 16-bit 96 kHz file was short by `44100/96000` (0.919s instead of 2.00s). A packed 24-bit 44.1 kHz file was short by the 16-bit-stereo byte size (1.333s instead of 2.00s). This shntool seeks as 16-bit 44.1 kHz CD audio. Cuearr does not publish that result.

## One-hour rerun after sample offsets

Image `cuearr:samples`, version `ec125e4`. The same mono 24-bit 96 kHz extensible WAV (1,036,800,102 bytes, 3600 seconds) was dropped again. Cuearr split it with `flac --skip/--until`. Job `0bc3e6e9-04b1-40fc-9a69-248865b6cd04` completed in about 17.5 seconds. The split itself took 6480 ms.

| Track | Samples | Bytes |
|---|---|---|
| `01 - First Half.flac` | 172,800,000 | 435,307,004 |
| `02 - Second Half.flac` | 172,800,000 | 435,306,850 |

172,800,000 samples at 96 kHz is exactly 30 minutes. Peak staging was **870,614,065 bytes** (the tracks being written, not a second copy of the WAV). Container RSS stayed about **8–11 MiB**. Free space on the download volume fell by about 930 MB and returned when the files were removed.

A 16-bit 44.1 kHz album queued during the hour job was claimed at 02:09:43, immediately after the hour job finished, and its split completed. Both Lidarr imports failed as unknown artists (`Failed to import`). The artist count stayed **7725**. The watch folders, the published folders, and staging were removed.

## CI

| Commit | Workflow |
|---|---|
| `e4537a2` | [48690334646](https://github.com/marcatos/cuearr/actions/runs/48690334646) test and web success |
| `0cb59a0` | [48693023823](https://github.com/marcatos/cuearr/actions/runs/48693023823) test and web success |
| `62ae18c` | [48693971704](https://github.com/marcatos/cuearr/actions/runs/48693971704) test and web success |
| `ec125e4` | [48695800163](https://github.com/marcatos/cuearr/actions/runs/48695800163) test and web success |
| `5a8c6ed` | [48697487424](https://github.com/marcatos/cuearr/actions/runs/48697487424) test and web success |
| `45d6bce` (`v0.10.0`) | [48698132593](https://github.com/marcatos/cuearr/actions/runs/48698132593) release, image, test, and web success |
| `5b6e2f9` | [48699477504](https://github.com/marcatos/cuearr/actions/runs/48699477504) test and web success |

## v0.10.0 on CT184

Image `cuearr:main5a8c6ed`, version `5a8c6ed`, on the existing container. The stored password was not changed. Plex was not called. No Lidarr artist was added.

A listener on the CT (port 18787, reached from the container through the Docker bridge) received a webhook whose JSON had event `completed` and a job id. `GET /api/v1/metrics` with the API key returned 200 and included the job, import, and duration series. The same URL without a key returned 401. Settings were then restored: metrics off, webhook empty, Plex refresh off, min free space 256 MB.

The download volume has terabytes free, and the setting caps at 1 TiB, so that floor cannot fail a job there. A loop mount is not available in this LXC. A one-off container with a 40 MB tmpfs as `/out` and the default 256 MB floor logged `configured minimum`. That container was removed. It did not use the library.

Eight wrong passwords from the container loopback returned 401. The ninth returned 429. A wrong password through the published port stayed 401, and the real password returned 200. A restart cleared the in-memory map. Login returned 200 again.

CT184 was then moved to `ghcr.io/marcatos/cuearr:v0.10.0` (digest `sha256:330d715a9ac794b13cc86a8c2de776eebcdc711d540fd00fc8bc41eb2ef45553`), same volume, binds, user, and restart policy. Health was ok, `cuearr version` printed `v0.10.0`, the process uid was 1000, login returned 200, and the LAN health check returned 200. A four-second 16-bit 44.1 kHz stereo album completed as `01 - One.flac` and `02 - Two.flac`, 88200 samples each. Both unknown-artist imports failed. No artist name containing Cuearr remained. The count stayed **7725**. The watch folder and the published folder were removed.
