# Unraid VM and isolated Plex, 2026-12-11

Production Lidarr (CT136) and production Plex (CT114, `10.100.30.52`) were not changed. CT184's UI password was not changed. No new Lidarr artist was added. The artist count stayed **7725**.

## Guests

| Guest | Node | ID | Address | Boot |
|---|---|---|---|---|
| Unraid 7.4.0 trial | pve03 | VM **185** `unraid-test` | `http://10.100.30.185/` | `onboot=0` |
| Isolated Plex 1.43.6.11212 | pve03 | CT **186** `plex-test` | `http://10.100.30.186:32400/web` | `onboot=0` |

Both addresses were free in Kea and did not answer ping before the guests were created. The Unraid disk is the official `unraid-vm-7.4.0.qcow2` (sha256 `5d2c32c89ac0e40ef72c6c869b85fb97b89af8b033d37a44063d92c562920ad0`), attached as NVMe. Two extra disks are 16 GB and 8 GB. The root password for VM 185 is only in `/root/unraid-test-root.txt` on pve03, mode 600.

Cleanup, from pve03:

```bash
qm stop 185 && qm destroy 185 --purge 1
rm -rf /hot/unraid-test
pct stop 186 && pct destroy 186 --purge 1
```

## Unraid

The WebGUI answers on port 80 and redirects to registration until a root password exists. After a local password is set, `/Tools/Registration` is "Install Key": paste a key-file URL. There is no in-GUI trial button.

`/var/local/emhttp/var.ini` reports `regCheck="ENOFLASH3"`, `regTy="Flash device error"`, and an empty `flashGUID`. The internal boot pool is ZFS, not a USB flash device, so a key cannot be installed from this VM as it stands. The array stays `STOPPED`. Docker is not running, so the container was not created.

Unraid's dockerMan parser (`xmlToVar` / `xmlToCommand` in `dynamix.docker.manager`) accepts `deploy/unraid/cuearr.xml`. With the bridge driver table filled in, the generated command publishes `8787:8787/tcp`, mounts `/data`, `/watch`, and `/out`, sets the masked password and API key variables, and uses `ghcr.io/marcatos/cuearr:latest`. The icon URL returns HTTP 200. Issue [#29](https://github.com/marcatos/cuearr/issues/29) stays open until the container actually runs.

What is still needed: sign in at the WebGUI, obtain a trial or paid key from an Unraid account, and install that key. If `ENOFLASH3` remains, the boot device still is not a flash GUID Unraid will license. Do not point this VM at the production array.

## Isolated Plex

`GET /identity` reports `claimed="0"`. `GET /library/sections` is 401 until `allowedNetworks` includes `10.100.30.0/24`. After that, a music section `CuearrTest` was created at `/from-cuearr` (section id 1) with no Plex.tv claim token. CT186 mounts only `/hot/downloads/cuearr-test/out`, not the production music library.

Cuearr on CT184, still `ghcr.io/marcatos/cuearr:v0.10.2`, was pointed at a fake Lidarr on the CT (so the real server was not called) and at `http://10.100.30.186:32400` section 1, with `/out` rewritten to `/from-cuearr`. A four-second 16-bit 44.1 kHz album completed and imported. Cuearr logged `plex refresh requested`. Plex logged:

`200 GET /library/sections/1/refresh?path=/from-cuearr/Cuearr%20Plex%20Proof%20-%20Refresh%20(2026)` from `10.100.30.184`, then `Scanning /from-cuearr/Cuearr Plex Proof - Refresh (2026)`.

The album files were removed after the scan started, so the matcher returned 0 results. Settings on CT184 were put back: Plex refresh off, Lidarr URL restored. The test folders were removed.
