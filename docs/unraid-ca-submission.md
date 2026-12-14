# Unraid Community Applications submission (#42)

Status: done. Cuearr was approved and is live in the [CA catalog](https://ca.unraid.net/apps?category=all&q=Cuearr) (marcatos' Repository), the [support thread](https://forums.unraid.net/topic/201591-support-cuearr-split-imagecue-albums-for-lidarrplex/) is public, and a fresh install from CA passed on 2026-12-12 ([record](unraid-ca-install-2026-12-12.md)). The checklist below is kept for future template changes.

## What CI checks on every push and pull request

`go test ./deploy/unraid` (part of `go test ./...`):

- `deploy/unraid/cuearr.xml` is strict, well-formed XML with `<Container version="2">`.
- Required fields are present: `Name`, `Repository` (`ghcr.io/marcatos/cuearr:latest`), `Registry`, `Network`, `Support`, `Project`, `Overview`, `Category`, `WebUI`, `TemplateURL`, `Icon`. URLs are https, and `TemplateURL` is the raw `main` URL of the file itself.
- `Privileged` is `false`. `ExtraParams` has `--user 99:100` and no `--privileged`, `--cap-add`, `--device` or host network/pid.
- `Category` uses only known CA categories and includes `MediaApp:Music`. `Overview` is plain text, 100–2000 bytes.
- `Icon` points to a file in this repository that decodes as a **PNG**, square, 256–1024 px.
- Every `Config` has Name/Target/Type/Display/Required/Mask, and targets are unique. Port `8787/tcp` is there, `WebUI` uses `[PORT:8787]`, and `/data`, `/watch`, `/out` are required paths with `/mnt/user/...` defaults. Each `CUEARR_*` variable must be one the binary actually reads, and password/key/secret variables are masked.
- `ca_profile.xml` (repository root) has a non-empty `<Profile>`, and its icon and web page match the template.

## Fixed during the audit (2026-12-12)

- `docs/branding/cuearr-icon.png` was a JPEG with a `.png` name. It is now a real 512×512 PNG (same artwork).
- The template exposed `CUEARR_WATCH_DIR`, which cuearr never reads. The variable is `CUEARR_WATCH_DIRS` (comma-separated), so the override did nothing.
- Added `ca_profile.xml`. The CA submission scan blocks finalization without one.

## Manual URL check before submitting

```bash
for u in \
  https://raw.githubusercontent.com/marcatos/cuearr/main/deploy/unraid/cuearr.xml \
  https://raw.githubusercontent.com/marcatos/cuearr/main/docs/branding/cuearr-icon.png \
  https://raw.githubusercontent.com/marcatos/cuearr/main/ca_profile.xml \
  https://github.com/marcatos/cuearr https://github.com/marcatos/cuearr/issues; do
  printf '%s %s\n' "$(curl -s -o /dev/null -w '%{http_code}' -L "$u")" "$u"
done
curl -sL https://raw.githubusercontent.com/marcatos/cuearr/main/docs/branding/cuearr-icon.png | file -   # PNG image data, 512 x 512
docker manifest inspect ghcr.io/marcatos/cuearr:latest >/dev/null && echo "image public"
```

Every URL must return 200, and the GHCR package must be public. Check this after the commit that fixes the icon is pushed, because raw URLs serve `main`.

## Submission (owner)

1. Push `main` so the raw URLs serve the fixed icon, template and `ca_profile.xml`.
2. Create the support thread on forums.unraid.net (Docker Containers board) with the text below. Then add `<Forum>` to `ca_profile.xml` and point `<Support>` in the template at the thread, or keep GitHub issues.
3. Go to https://ca.unraid.net/submit/, enter `https://github.com/marcatos/cuearr`, run **Validate and scan**, and fix any warning. The scan checks template XML, `ca_profile.xml`, license (MIT) and support links, and runs a duplicate sweep.
4. Submit. Approved apps appear after the next catalog build.
5. On a **test** Unraid host (never the production array), install Cuearr from the CA catalog. Then:
   - wait for `healthy`;
   - drop the synthetic album (`scripts/generate_fixture.sh`) into the watch share and confirm it splits;
   - `docker restart Cuearr` and confirm `cuearr.db` and the job are still there.
   Record versions, date and result in `docs/unraid-ca-install-<date>.md`, and link the CA entry from README.

### Ready-to-paste listing details

- **Repository:** `https://github.com/marcatos/cuearr`
- **Template:** `deploy/unraid/cuearr.xml` (`https://raw.githubusercontent.com/marcatos/cuearr/main/deploy/unraid/cuearr.xml`)
- **Image:** `ghcr.io/marcatos/cuearr:latest` (linux/amd64, linux/arm64; native `HEALTHCHECK`)
- **Category:** `MediaApp:Music Tools:`
- **License:** MIT
- **Support:** https://forums.unraid.net/topic/201591-support-cuearr-split-imagecue-albums-for-lidarrplex/ (bugs: https://github.com/marcatos/cuearr/issues)
- **Short description:** Splits lossless image+CUE albums into verified per-track FLACs so Lidarr and Plex can import them.

### Forum support thread (draft)

> **[Support] Cuearr: split image+CUE albums for Lidarr/Plex**
>
> Cuearr watches a folder (or takes Lidarr Connect webhooks) for one-file FLAC/WAV/APE/WavPack albums with a .cue sheet. It splits them into per-track FLACs and marks a job `completed` only after it has checked track count, decode, durations and tags. It then publishes the album as `Artist - Album (Year)` where Lidarr can import it. Originals are never modified.
>
> - Image: `ghcr.io/marcatos/cuearr:latest`
> - Web UI: port 8787 (password, API key or OIDC)
> - Template: runs as `--user 99:100` (nobody:users), so it can write `/mnt/user/appdata/cuearr`.
> - Mounts: `/data` (SQLite queue and settings), `/watch` (incoming albums), `/out` (split tracks for Lidarr).
> - Back up with `cuearr backup` before upgrading (see docs/sqlite-backup.md).
>
> Docs: https://github.com/marcatos/cuearr · Bugs: https://github.com/marcatos/cuearr/issues

## Acceptance status (#42)

- [x] Template passes the repository's CA field checks in CI (no missing fields, not privileged). The CA scanner run is still to do.
- [ ] Fresh install **from CA** reaches `healthy`, splits the synthetic album and keeps `cuearr.db` across a restart (owner, test host).
- [ ] CA install run recorded in `docs/unraid-*.md` and README links the CA entry.
- [x] No production Unraid/Lidarr/Plex touched.
