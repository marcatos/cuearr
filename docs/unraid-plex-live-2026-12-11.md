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

With serial `qemu-unraid-test-185`, the local GUID was `46F4-0001--UNR-AID-TEST-185`. `https://keys.lime-technology.com/validate/guid` returned HTTP 403: `This Flash has an invalid GUID`. With serial `CUEARRVM185` the local GUID is `46F4-0001-0000-0CUEARRVM185`, `regCheck="ENOKEYFILE"`, `regTy="Unregistered"`, `flashVendor="QEMU"`, `flashProduct="QEMU_HARDDISK"`. The same endpoint then returned HTTP 403: `This Flash device is blacklisted`. DNS, NTP, and HTTPS to `account.unraid.net` and `keys.lime-technology.com` succeed, and `unraid-api` is online. The portal message "Unable to check your server state" matches that rejection: the account site cannot choose an action for a blacklisted GUID. The array stays `STOPPED`. Docker is not running.

The two 4 GB disks are thin on `vmdata` and allocate 0% after boot. They are online with SCSI serials `unraid-test-185-data1` and `unraid-test-185-data2` (`ID_SCSI_SERIAL`). Their by-id links are `scsi-0QEMU_QEMU_HARDDISK_drive-scsi1` and `drive-scsi2`. The USB image uses about 5 KB of the 256 MB sparse file. pve03 has no unused USB flash stick attached. The Nilox device is a HID, not storage.

Unraid's dockerMan parser (`xmlToVar` / `xmlToCommand` in `dynamix.docker.manager`) accepts `deploy/unraid/cuearr.xml`. With the bridge driver table filled in, the generated command publishes `8787:8787/tcp`, mounts `/data`, `/watch`, and `/out`, sets the masked password and API key variables, and uses `ghcr.io/marcatos/cuearr:latest`. The icon URL returns HTTP 200. Issue [#29](https://github.com/marcatos/cuearr/issues/29) stays open until the container actually runs.

The QEMU USB device and the 256 MB sparse image were removed. A Silicon Power 32 GB stick (`/dev/sdv` on pve03, `13fe:6300`, model `Silicon-Power32G`) is passed through as `usb0`. It was reformatted as MBR with one FAT32 partition labeled `UNRAID` and was unmounted on the host before the VM started. Local registration is `regCheck="ENOKEYFILE"`, `regTy="Unregistered"`, `flashVendor="UFD_3.0"`, `flashProduct="Silicon-Power32G"`, `flashGUID="13FE-6300-0721-08BD8305B508"`. `https://keys.lime-technology.com/validate/guid` returns HTTP 200. The body says `registered=true`, `trialEligible=false`, `highestRegType=Pro`, `replaceable=true`, `keyfileVerified=false`. It is not blacklisted, and it is not eligible for a new 30-day trial. The WebGUI at `http://10.100.30.185/` redirects to Tools → Registration. Do not point this VM at the production array.

## Isolated Plex

`GET /identity` reports `claimed="0"`. `GET /library/sections` is 401 until `allowedNetworks` includes `10.100.30.0/24`. After that, a music section `CuearrTest` was created at `/from-cuearr` (section id 1) with no Plex.tv claim token. CT186 mounts only `/hot/downloads/cuearr-test/out`, not the production music library.

Cuearr on CT184, still `ghcr.io/marcatos/cuearr:v0.10.2`, was pointed at a fake Lidarr on the CT (so the real server was not called) and at `http://10.100.30.186:32400` section 1, with `/out` rewritten to `/from-cuearr`. A four-second 16-bit 44.1 kHz album completed and imported. Cuearr logged `plex refresh requested`. Plex logged:

`200 GET /library/sections/1/refresh?path=/from-cuearr/Cuearr%20Plex%20Proof%20-%20Refresh%20(2026)` from `10.100.30.184`, then `Scanning /from-cuearr/Cuearr Plex Proof - Refresh (2026)`.

The album files were removed after the scan started, so the matcher returned 0 results. Settings on CT184 were put back: Plex refresh off, Lidarr URL restored. The test folders were removed.
