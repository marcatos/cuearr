# Path C live proof — 2026-12-10

Live run of [Path C](lidarr-plex-demo.md#path-c--cuearr-requests-lidarr-import) against the homelab Lidarr. Cuearr image `ghcr.io/marcatos/cuearr:v0.5.1`. No existing CT, VM, Lidarr setting, root folder, download client, or indexer was changed. The only Lidarr write was one `DownloadedAlbumsScan`.

## Result

| Step | Outcome |
|---|---|
| Synthetic FLAC+CUE split | Job `2f3f446e-7f88-4a97-a457-4d8513b13333` reached `completed`. Two FLACs under the dedicated folder. |
| Cuearr import state | `imported`, empty `import_error`. |
| Lidarr command | `DownloadedAlbumsScan` `completed` / `unsuccessful`, message `Failed to import`, duration about 0.47s. Path was the mapped guest path below. |
| Music library | No artist matching the fixture. `GET /api/v1/artist` (7725 artists) had no Cuearr name. A name search under `/data/media/music` found nothing. |
| Files left behind | The two FLACs are still in `/data/downloads/cuearr-test/out/15a24743…/`. Nothing was copied into the music root. |

Cuearr treats “Lidarr accepted the command” as import success. This run shows that acceptance is not a finished import.

## Host

Temporary LXC only. CT136 (`lidarr`, `10.100.30.62`) was not restarted and its config mtime did not change.

| Item | Value |
|---|---|
| Node | pve03 `10.100.10.13` |
| CTID | **184** `cuearr-test` |
| IP | `10.100.30.184/24`, VLAN tag 30, gateway `10.100.30.1`, DNS `10.100.30.53` |
| Template | `debian-13-standard_13.1-2_amd64` |
| Resources | 2 cores, 2048 MB RAM, 512 MB swap, 8 GB on `fast-vm`, `onboot 0` |
| Privilege | unprivileged, same idmap as the media stack (`u/g 1000 → 1000`) |
| Mounts | host `/hot/downloads` → `/data/downloads`; host `/mnt/media/Music` → `/data/media/music` |
| Features | `nesting=1,keyctl=1,fuse=1` |
| Image | `ghcr.io/marcatos/cuearr:v0.5.1` (Docker 26.1.5 inside the CT) |

Kea had no reservation for `10.100.30.184`. The address did not answer ping before create. CTID 184 was free on the cluster (highest existing id was 183).

Inside Lidarr the download mount is `/data/downloads`, not `/hot/downloads`. Both guests see the same host directory at `/data/downloads`, so the path map is only from Cuearr’s container path to that guest path:

`/out` → `/data/downloads/cuearr-test/out`

Lidarr received:

`/data/downloads/cuearr-test/out/15a24743e5978fdf8d58f65d25ca25008a2bfd7cf8f847bbdaa5699839361039`

Root folder, unchanged: `/data/media/music` (accessible).

## What was started

On the new CT only:

```bash
pct create 184 local:vztmpl/debian-13-standard_13.1-2_amd64.tar.zst \
  --hostname cuearr-test --unprivileged 1 \
  --memory 2048 --swap 512 --cores 2 --rootfs fast-vm:8 \
  --net0 name=eth0,bridge=vmbr0,tag=30,ip=10.100.30.184/24,gw=10.100.30.1 \
  --nameserver 10.100.30.53 --searchdomain lab.internal \
  --features nesting=1,keyctl=1,fuse=1 --onboot 0 \
  --ostype debian --arch amd64
# then the idmap lines and the two mp lines were appended to /etc/pve/lxc/184.conf
pct start 184
```

Docker, sox, flac, and ffmpeg were installed inside CT184. The container publish is:

```bash
docker run -d --name cuearr --restart unless-stopped \
  --env-file /root/cuearr-proof.env \
  -p 8787:8787 \
  -v cuearr-data:/data \
  -v /data/downloads/cuearr-test/watch:/watch \
  -v /data/downloads/cuearr-test/out:/out \
  ghcr.io/marcatos/cuearr:v0.5.1
```

The album was six seconds of silence, two tracks, performer `Cuearr Test Proof`, title `Path C Proof`. Health returned `ok`, `sqlite_ok`, and `shntool_ok`.

Settings PUT kept `watch_dirs=["/watch"]`, `out_dir=/out`, `engine=shntool`, enabled Lidarr import, poll interval 0, and the path map above. The API key was not logged.

A first album, split before the connector was enabled, ended `import_status=skipped`. `POST /api/v1/jobs/{id}/import` then returned **500** `conflict: cannot request import from status "skipped"`. The proof used a second album so the connector was already on.

## Permissions

Output files are `1000:1000` mode `664` (group `media` inside Lidarr’s view). Directories are `2755`. Lidarr’s process can read them (`namei` from CT136). The failed import is not a permission error.

## Remove the test

Nothing was added under `/data/media/music`, so there is no library album to delete.

The synthetic files live only under host `/hot/downloads/cuearr-test` (guest `/data/downloads/cuearr-test`). Remove that directory and the CT when the proof is no longer needed:

```bash
ssh root@10.100.10.13
rm -rf /hot/downloads/cuearr-test
pct stop 184
pct destroy 184 --purge 1
```

Do not delete `/hot/downloads` itself.

## Rerun after the fixes (same CT, image built from this branch)

The container was rebuilt as `cuearr:pathc` and started again on CT184. A second synthetic album used performer `Cuearr Rerun Proof`, album `Path C Rerun`, tracks `Rerun One` and `Rerun Two`, `REM DATE 2026`.

| Check | Outcome |
|---|---|
| Layout | `/data/downloads/cuearr-test/out/Cuearr Rerun Proof/Path C Rerun/` |
| Files | `01 - Rerun One.flac`, `02 - Rerun Two.flac` |
| Tags on track 1 | `TITLE=Rerun One`, `ARTIST=Cuearr Rerun Proof`, `ALBUMARTIST=Cuearr Rerun Proof`, `ALBUM=Path C Rerun`, `TRACKNUMBER=1`, `DATE=2026` |
| Cuearr import | `failed`, error `lidarr command 327475 unsuccessful: Failed to import` |
| Manual reimport | `POST /api/v1/jobs/{id}/import` returned **200** with `import_status=failed` and the same Lidarr message (command 327478). It no longer returns 500 for a skipped or failed job. |
| Library | No `Cuearr*` directory under `/data/media/music`. |

Lidarr still refuses the scan because `Cuearr Rerun Proof` is not an artist it already has. `DownloadedAlbumsScan` does not create artists. A scan that matched a monitored album would copy files into `/data/media/music`, which would change the real library, so that was not attempted. The user flow is: add or already have the artist and album in Lidarr, then let Path C scan the split folder. Adding that artist is a Lidarr library change and was left undone.

## Successful import (Chris Zabriskie — Stunt Island)

Lidarr only imports a folder whose **leaf name** parses as `Artist - Album (Year)`. `Artist/Album` was read as an unknown artist named after the album. `Artist - Album` without the year also failed to parse. `Chris Zabriskie - Stunt Island (2011)` imported.

The artist was not already in the library (7725 artists). MusicBrainz artist `cd661c5c-c9ce-42ff-83f8-7b1dd1515d64`, release `dcee23d7-818d-425f-906f-a1615e57c6d3` (`Stunt Island`, 2011-09-27, four tracks, about 43m 52s). Added with the existing profiles quality `Any` (id 1) and metadata `Standard` (id 1), root `/data/media/music`, `addOptions.monitor=none`, `searchForMissingAlbums=false`. Every other album was then set `monitored=false`; only `Stunt Island` stayed monitored. No album search was started.

The synthetic image was 2632 seconds of silence. The CUE used the MusicBrainz titles and index points `00:00:00`, `13:13:00`, `21:43:00`, `35:55:00`, plus `REM DATE 2011`. Cuearr job `7a718150-5669-403a-99d5-aa4caa656e44` finished `completed` / `imported`, output `/out/Chris Zabriskie - Stunt Island (2011)`. Lidarr’s command completed `successful` (`Importing 4 tracks`). `GET /api/v1/trackfile?albumId=65391` listed four files, 100% of the album:

| Track | Path | Bytes |
|---|---|---|
| 1 | `/data/media/music/Chris Zabriskie/01 - Take Off and Shoot a Zero.flac` | 144160 |
| 2 | `/data/media/music/Chris Zabriskie/02 - Land on the Golden Gate.flac` | 94886 |
| 3 | `/data/media/music/Chris Zabriskie/03 - Fly Inverted Past a Jenny.flac` | 154444 |
| 4 | `/data/media/music/Chris Zabriskie/04 - Pick Up a Convict on Alcatraz.flac` | 89152 |

Lidarr’s own naming put the tracks under the artist folder, not `Artist/Album`.

### Cleanup

`DELETE /api/v1/artist/7730?deleteFiles=true` returned 200. Artist count went from **7726** back to **7725**. The MusicBrainz id was gone. `/data/media/music` had no `*zabriskie*` directory. An unrelated file `Maceo Plex/11-maceo_plex-dexters_flight.mp3` was still there. The Stunt Island watch folder, the published folder, and the parse probes under `/data/downloads/cuearr-test` were removed. CT184 was left running. Earlier trial artists (Dexter Britain, Broke For Free) were deleted the same way before this run; the count was 7725 after each removal.

## Rough edges that remain

1. **Unknown albums cannot be imported by the scan alone.** Cuearr now reports the Lidarr failure honestly. Getting a file into the music root still needs the artist and album to exist in Lidarr first.
2. **This worker cannot host the proof.** `10.100.30.111` has no `shntool`, `flac`, Docker, or the media mounts. Path C needs a guest that bind-mounts `/hot/downloads` the same way Lidarr does.
