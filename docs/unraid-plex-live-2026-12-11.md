# Unraid VM and isolated Plex, 2026-12-11

Production Lidarr (CT136) and production Plex (CT114, `10.100.30.52`) were not changed. CT184's UI password was not changed. No new Lidarr artist was added. The artist count stayed **7725**.

## Guests

| Guest | Node | ID | Address | Boot |
|---|---|---|---|---|
| Unraid 7.4.0 trial | pve03 | VM **185** `unraid-test` | `http://10.100.30.185/` | `onboot=0` |
| Isolated Plex 1.43.6.11212 | pve03 | CT **186** `plex-test` | `http://10.100.30.186:32400/web` | `onboot=0` |

Both addresses were free in Kea and did not answer ping before the guests were created. The Unraid boot disk is the official `unraid-vm-7.4.0.qcow2` (sha256 `5d2c32c89ac0e40ef72c6c869b85fb97b89af8b033d37a44063d92c562920ad0`), attached as NVMe (`serial=UNRAIDBOOT0001`). Two data disks are 4 GB thin volumes on `vmdata` (`serial=unraid-test-185-data1` and `unraid-test-185-data2`). The QEMU USB image was removed after Lime Technology blacklisted vendor `46f4`. The license device is now the physical Silicon Power stick passed through as `usb0`. The root password for VM 185 is only in `/root/unraid-test-root.txt` on pve03, mode 600.

Cleanup, from pve03:

```bash
qm stop 185 && qm destroy 185 --purge 1
rm -rf /hot/unraid-test
pct stop 186 && pct destroy 186 --purge 1
```

## Unraid

The WebGUI answers on port 80. After a local password is set, `/Tools/Registration` is "Install Key": paste a key-file URL. The browser UI also has Start Trial, which opens Unraid Connect. That sign-in was not performed.

A whole-disk FAT image labeled `UNRAID` was not enough: Unraid saw the QEMU stick and reported `regCheck="ENOFLASH4"`, `regTy="Flash device error"`, and an empty GUID. The same image with an MBR partition labeled `UNRAID` is recognized locally. Vendor and product were left at QEMU's defaults (`46f4:0001`, product `QEMU HARDDISK`). They were not rewritten to a real USB vendor.

With serial `qemu-unraid-test-185`, the local GUID was `46F4-0001--UNR-AID-TEST-185`. `https://keys.lime-technology.com/validate/guid` returned HTTP 403: `This Flash has an invalid GUID`. With serial `CUEARRVM185` the local GUID is `46F4-0001-0000-0CUEARRVM185`, `regCheck="ENOKEYFILE"`, `regTy="Unregistered"`, `flashVendor="QEMU"`, `flashProduct="QEMU_HARDDISK"`. The same endpoint then returned HTTP 403: `This Flash device is blacklisted`. DNS, NTP, and HTTPS to `account.unraid.net` and `keys.lime-technology.com` succeed, and `unraid-api` is online. The portal message "Unable to check your server state" matches that rejection: the account site cannot choose an action for a blacklisted GUID. The array stayed `STOPPED` and Docker was not running at that point (see the live check below).

The two 4 GB disks are thin on `vmdata` and allocate 0% after boot. They are online with SCSI serials `unraid-test-185-data1` and `unraid-test-185-data2` (`ID_SCSI_SERIAL`). Their by-id links are `scsi-0QEMU_QEMU_HARDDISK_drive-scsi1` and `drive-scsi2`. The USB image uses about 5 KB of the 256 MB sparse file. pve03 has no unused USB flash stick attached. The Nilox device is a HID, not storage.

Unraid's dockerMan parser (`xmlToVar` / `xmlToCommand` in `dynamix.docker.manager`) accepts `deploy/unraid/cuearr.xml`. With the bridge driver table filled in, the generated command publishes `8787:8787/tcp`, mounts `/data`, `/watch`, and `/out`, sets the masked password and API key variables, and uses `ghcr.io/marcatos/cuearr:latest`. The icon URL returns HTTP 200. Issue [#29](https://github.com/marcatos/cuearr/issues/29) needed the container to actually run; that was checked later the same day (see the live check below).

The QEMU USB device and the 256 MB sparse image were removed. A Silicon Power 32 GB stick (`/dev/sdv` on pve03, `13fe:6300`, model `Silicon-Power32G`) is passed through as `usb0`. It was reformatted as MBR with one FAT32 partition labeled `UNRAID` and was unmounted on the host before the VM started. Local registration is `regCheck="ENOKEYFILE"`, `regTy="Unregistered"`, `flashVendor="UFD_3.0"`, `flashProduct="Silicon-Power32G"`, `flashGUID="13FE-6300-0721-08BD8305B508"`. `https://keys.lime-technology.com/validate/guid` returns HTTP 200. The body says `registered=true`, `trialEligible=false`, `highestRegType=Pro`, `replaceable=true`, `keyfileVerified=false`. It is not blacklisted, and it is not eligible for a new 30-day trial. The WebGUI at `http://10.100.30.185/` redirects to Tools → Registration. Do not point this VM at the production array.

## Isolated Plex

`GET /identity` reports `claimed="0"`. `GET /library/sections` is 401 until `allowedNetworks` includes `10.100.30.0/24`. After that, a music section `CuearrTest` was created at `/from-cuearr` (section id 1) with no Plex.tv claim token. CT186 mounts only `/hot/downloads/cuearr-test/out`, not the production music library.

Cuearr on CT184, still `ghcr.io/marcatos/cuearr:v0.10.2`, was pointed at a fake Lidarr on the CT (so the real server was not called) and at `http://10.100.30.186:32400` section 1, with `/out` rewritten to `/from-cuearr`. A four-second 16-bit 44.1 kHz album completed and imported. Cuearr logged `plex refresh requested`. Plex logged:

`200 GET /library/sections/1/refresh?path=/from-cuearr/Cuearr%20Plex%20Proof%20-%20Refresh%20(2026)` from `10.100.30.184`, then `Scanning /from-cuearr/Cuearr Plex Proof - Refresh (2026)`.

The album files were removed after the scan started, so the matcher returned 0 results. Settings on CT184 were put back: Plex refresh off, Lidarr URL restored. The test folders were removed.

## Live check on Unraid 7.4.0 Pro, 2026-12-11 (issue #29)

Run from 23:13 to 23:23 CET. Production Lidarr (CT136, 7725 artists) and production Plex were not touched. CT184's UI password was not changed. VM 185, CT184 and CT186 are all still `onboot=0`. No key, password or token is recorded here.

### License

The registered Pro key file was copied to `/boot/config/Pro.key` (256 bytes, mode 600) and the VM was rebooted. After the reboot `var.ini` reports `regTy="Pro"`, `regTo="Simone Marcato"`, `regGUID="13FE-6300-0721-08BD8305B508"` and `flashGUID="13FE-6300-0721-08BD8305B508"`, and `regFILE="/boot/config/Pro.key"`. Unraid 7.4.0 has no `regState` field in `var.ini`; the GUID match and `regTy="Pro"` are the signal. The USB passthrough (`usb0: host=13fe:6300,usb3=1`) survived the reboot.

### Array and Docker

`data1` (`scsi-0QEMU_QEMU_HARDDISK_drive-scsi1`, `sda`) was assigned as `disk1` with the `emhttpd` command socket (`emcmd`: `changeDevice`, then `cmdStart` with `startState=NEW_ARRAY`, then `cmdFormat`). `data2` stayed unassigned. The first start left the disk "Unmountable: unsupported or no file system"; the format gave XFS and it mounted at `/mnt/disk1` (4.0 GB, `/mnt/user` is the same pool). `mdState="STARTED"`, `fsState="Started"`.

`/boot/config/docker.cfg` was set to `DOCKER_ENABLED="yes"` and `DOCKER_IMAGE_SIZE="2"`: the default 20 GB image does not fit a 4 GB disk. The array start created `/mnt/user/system/docker/docker.img` (2 GiB) and `/mnt/user/appdata`, mounted the image on `/var/lib/docker` (btrfs) and started Docker 29.8.2.

### Template and container

`deploy/unraid/cuearr.xml` was fetched from `main` into `/boot/config/plugins/dockerMan/templates-user/my-Cuearr.xml`. It parses (name `Cuearr`, 9 `Config` entries, repository `ghcr.io/marcatos/cuearr:latest`). A random password and API key were written into it. Unraid's own `xmlToCommand` (`dynamix.docker.manager`, with `create_paths=true`) produced the `docker create` command, and the container was created and started from that command.

The first run **failed**: the container exited with code 1 and `serve: migrate: unable to open database file: out of memory (14)`. The image runs as uid 1000 (`useradd --uid 1000`), but Unraid created `/mnt/user/appdata/cuearr` as `nobody:users` mode 755, so uid 1000 could not write the SQLite file. The template now sets `<ExtraParams>--user 99:100</ExtraParams>`, the usual Unraid convention. With it the container started and kept running.

| Check | Result |
|---|---|
| Image | `ghcr.io/marcatos/cuearr:latest`, v0.10.2, id `f41dc52d8c7d`, digest `sha256:e0b6db46256c7a4ab9ebd6ba569fa51871d8f87fbb370052ebf6579d4b1bda53` |
| `docker ps` | `Cuearr` Up, `0.0.0.0:8787->8787/tcp`; process `uid=99 gid=100(users)` |
| `GET /api/v1/health` | 200, `{"ok":true,"shntool_ok":true,"sqlite_ok":true}` |
| `GET /` on `http://10.100.30.185:8787/` | 200, HTML |
| `GET /api/v1/jobs` | 401 without credentials, 200 with `X-Api-Key` |
| `GET /api/v1/diagnostics` | 200, `version v0.10.2`, `shntool` and `metaflac` available |
| Appdata | `/mnt/user/appdata/cuearr/cuearr.db` and `session.key`, `nobody:users`; both survive `docker restart Cuearr`, and the job list still holds the test job afterwards |
| Binds | `/mnt/user/appdata/cuearr:/data`, `/mnt/user/music/cue-incoming:/watch`, `/mnt/user/music/cue-ready:/out`, all `rw` |

The container has no Docker `HEALTHCHECK`, so `docker inspect` shows no health state; `/api/v1/health` is the health signal.

### Split, Lidarr import and Plex refresh

A six-second 44.1 kHz stereo FLAC image with a two-track CUE sheet, named `Cuearr Unraid Proof - Docker (2026)`, was created inside `/watch` with the container's own `ffmpeg` and `flac`. The watcher picked it up. The job went to `completed` with `import_status=imported` on the first attempt (engine `shntool`). `/out` held `01 - One.flac`, `02 - Two.flac` and the publication marker, owned `nobody:users`.

Lidarr was a throwaway stand-in on CT184 (`10.100.30.184:18686`, since stopped and removed) that answered `system/status`, `command` and `command/1`. It received `DownloadedAlbumsScan` for `/out/Cuearr Unraid Proof - Docker`. The real Lidarr was not contacted. Cuearr's settings for Plex were `http://10.100.30.186:32400`, section `1`, path map `/out` to `/from-cuearr`, no token (CT186's `allowedNetworks` already includes `10.100.30.0/24`). Cuearr logged `plex refresh requested` (section 1, 8 ms). The isolated Plex on CT186 logged `200 GET /library/sections/1/refresh?path=%2Ffrom-cuearr%2FCuearr+Unraid+Proof+-+Docker` from `10.100.30.185`, then `Scanning /from-cuearr/Cuearr Unraid Proof - Docker`. The scan warned that the folder does not exist, because CT186 does not mount the Unraid output.

Afterwards the Plex and Lidarr settings were put back to empty and off, the fixture folders were deleted from `/watch` and `/out`, and the test job stays in the database. VM 185 stays up with the array started and the `Cuearr` container running; the container has no restart policy, and Unraid autostart is not enabled.