# Cuearr — roadmap batches

Canonical strategy: [`product-strategy-2026-09-10.md`](product-strategy-2026-09-10.md)  
Tracker: [GitHub Issues](https://github.com/marcatos/cuearr/issues) · [**Cuearr Roadmap** project](https://github.com/users/marcatos/projects/1) · [Milestones](https://github.com/marcatos/cuearr/milestones) · at most **three active** priorities at a time.

Filter by label: [`batch:b1`](https://github.com/marcatos/cuearr/labels/batch%3Ab1) … [`batch:b10`](https://github.com/marcatos/cuearr/labels/batch%3Ab10).

### Project views

| View | What it shows |
|------|----------------|
| [Active now](https://github.com/users/marcatos/projects/1/views/4) | Current board priorities |
| [P0 must-fix](https://github.com/users/marcatos/projects/1/views/3) | `priority:p0` |
| [Kanban](https://github.com/users/marcatos/projects/1/views/2) | Status board (Todo / In Progress / Blocked / Backlog / Done) |
| [Queued later](https://github.com/users/marcatos/projects/1/views/5) | B7–B8 |
| [Roadmap](https://github.com/users/marcatos/projects/1/views/6) | Timeline by milestone due dates |
| [All issues](https://github.com/users/marcatos/projects/1/views/1) | Full table |

Project Status: **Todo** = active ready · **Blocked** = waiting on dependency · **Backlog** = later batches.

## Batch map

| Batch | Horizon | Theme | Exit criterion | Milestone | Issues |
|-------|---------|-------|----------------|-----------|--------|
| **B0** | Done when merged | Docs hygiene | Strategy + batches linked; README backlog accurate | — | docs commits |
| **B1** | **Done** (2026-09) | Prove the promise | Repeatable Docker→split→Lidarr/Plex; CI refuses false `completed` | [M1](https://github.com/marcatos/cuearr/milestone/1) due 2026-09-24 | [#15](https://github.com/marcatos/cuearr/issues/15) [#16](https://github.com/marcatos/cuearr/issues/16) [#17](https://github.com/marcatos/cuearr/issues/17) [#14](https://github.com/marcatos/cuearr/issues/14) [#18](https://github.com/marcatos/cuearr/issues/18) |
| **B2** | **Done** (2026-09) | File reliability | Staging/publish; no partial publish; no false completed on retry/restart | [M2](https://github.com/marcatos/cuearr/milestone/2) due 2026-10-08 | [#19](https://github.com/marcatos/cuearr/issues/19) [#20](https://github.com/marcatos/cuearr/issues/20) [#21](https://github.com/marcatos/cuearr/issues/21) [#22](https://github.com/marcatos/cuearr/issues/22) |
| **B3** | **Done** (2026-09) | Assisted beta | ≥4/5 testers finish first album without maintainer code changes | [M3](https://github.com/marcatos/cuearr/milestone/3) due 2026-10-22 | [#23](https://github.com/marcatos/cuearr/issues/23) [#24](https://github.com/marcatos/cuearr/issues/24) [#25](https://github.com/marcatos/cuearr/issues/25) |
| **B4** | **Done** (2026-09) | Real-case integration | Split vs import states separated; verified PCM WAV+CUE input | [M4](https://github.com/marcatos/cuearr/milestone/4) due 2026-12-10 | [#26](https://github.com/marcatos/cuearr/issues/26) [#27](https://github.com/marcatos/cuearr/issues/27) |
| **B5** | **Done** (2026-12, v0.10.4) | Stability & community | Corpus/policies; backups; Unraid verified if demanded | [M5](https://github.com/marcatos/cuearr/milestone/5) due 2027-03-10 | [#28](https://github.com/marcatos/cuearr/issues/28) [#29](https://github.com/marcatos/cuearr/issues/29) ([#10](https://github.com/marcatos/cuearr/issues/10) stays deferred) |
| **B6** | **Done** (2026-09) | [Positioning experiment](competitive-comparison.md) | 10-case comparison vs Unpackerr/Splittarr/Flacon before expanding | [M6](https://github.com/marcatos/cuearr/milestone/6) due 2026-09-24 | [#30](https://github.com/marcatos/cuearr/issues/30) |
| **B7** | Months 6–9 | v1.0 production readiness & distribution | Every released schema upgrades in CI; ≥50-case declared corpus at ≥95% with zero false `completed`; supported toolchain with SBOM/provenance; Unraid CA install verified → tag `v1.0.0` | [M7](https://github.com/marcatos/cuearr/milestone/7) due 2027-06-10 | [#39](https://github.com/marcatos/cuearr/issues/39) [#40](https://github.com/marcatos/cuearr/issues/40) [#41](https://github.com/marcatos/cuearr/issues/41) [#42](https://github.com/marcatos/cuearr/issues/42) |
| **B8** | Months 9–12, demand-gated | Operator experience & media ecosystem | Blocked CUE releases reach Cuearr without a webhook; media servers beyond Plex refresh after import; embedded-CUE FLACs split — each item only after a user asks for it | [M8](https://github.com/marcatos/cuearr/milestone/8) due 2027-09-10 | [#43](https://github.com/marcatos/cuearr/issues/43) [#44](https://github.com/marcatos/cuearr/issues/44) [#45](https://github.com/marcatos/cuearr/issues/45) |
| **B9** | Months 12–15, after v1.0 | Archive fidelity & operator ergonomics | An operator can preflight any folder without writing; a failed album produces a redacted bug report in one command; `completed` proves bit-exact PCM; original artwork/rip logs can travel with the album — demand-gated except the preflight | M9 (to create) | issues to create from `b9-issues.json` |
| **B10** | Months 15–18, after B9 ships | Next horizon: multi-disc fidelity, integration trust, release proof | Multi-disc albums import with correct `DISCNUMBER`/`DISCTOTAL`; webhook receivers can verify every notice and operators can see failed deliveries; every release binary is executed before it is published; WavPack embedded CUE only on demand | M10 (to create) | issues to create from `b10-issues.json` |

## Active priorities (now)

**B7 — v1.0 production readiness & distribution** (code complete, shipped in v0.12.0; two manual gates left before `v1.0.0`):

1. [#39](https://github.com/marcatos/cuearr/issues/39) upgrade and compatibility gate — **in CI**: a fixture per released schema restored and migrated (`testdata/schemas/`), the [v1 compatibility contract](compatibility.md), the [soak harness](soak.md) fast mode. **Left:** the 7-day soak on a test host — **running** since 2026-12-12 22:39 CET on a dedicated test container (`scripts/soak.sh 168h` + the published `v0.12.3` image), due 2026-12-19.
2. ~~[#40](https://github.com/marcatos/cuearr/issues/40) declared corpus of ≥50 synthetic cases with a pass-rate report~~ — **done in v0.11.0**: 83 cases (91 on `main` with the embedded-CUE cases), CI job `corpus` gates zero false `completed` and ≥95% ([report](corpus-report.md)).
3. ~~[#41](https://github.com/marcatos/cuearr/issues/41) supported Go toolchain, digest-pinned bases, SBOM/provenance, `govulncheck`~~ — **done in v0.11.0**: Go 1.27.5 from `go.mod`, digest-pinned trixie bases with Dependabot, `govulncheck` clean, SBOM + provenance + GitHub attestations ([releasing](releasing.md#supply-chain-sbom-and-provenance)).
4. [#42](https://github.com/marcatos/cuearr/issues/42) Unraid Community Applications — **template validated in CI** with a [submission checklist](unraid-ca-submission.md). **Left:** the CA submission and one install from CA.

**B8 — Operator experience & media ecosystem** (shipped in v0.12.0, tested against fake servers and synthetic FLACs; each still needs its live proof):

1. [#43](https://github.com/marcatos/cuearr/issues/43) Lidarr queue poller (`lidarr_queue_poll_interval_sec`, off by default). **Done:** live proof with Lidarr 3.1.6 + Transmission on 2026-12-12 ([report](lidarr-queue-proof-2026-12-12.md)).
2. [#44](https://github.com/marcatos/cuearr/issues/44) Jellyfin and Navidrome refresh after import ([media servers](media-servers.md)). Settings **Test** buttons per server are on `main` (`POST /api/v1/jellyfin/test`, `/api/v1/navidrome/test`). **Left:** one live check per server on an isolated instance.
3. [#45](https://github.com/marcatos/cuearr/issues/45) FLACs with an embedded CUE sheet ([corpus policies](corpus-policies.md)); the CI e2e splits a `CUESHEET` block and a `CUESHEET` tag fixture. The declared corpus now has 8 `embedded` cases (tag, block, tag+block, sidecar wins, accents/CRLF; plain FLAC, one-track sheet and data track rejected). **Left:** a real foobar2000/EAC rip.

**Completed:** **B1**–**B6**. B5 closed with v0.10.4: explicit corpus rules for UTF-16 sheets, data tracks, inter-track gaps, `PREGAP`/`POSTGAP`, and sibling disc folders ([corpus policies](corpus-policies.md)); a tested backup → restore → migrate path ([SQLite backup](sqlite-backup.md)); Unraid 7.4.0 Pro verified with `--user 99:100`; a native Docker `HEALTHCHECK`. Lidarr Path C has one live proof. Plex playback does not.

## Post-B5 direction (B7–B8)

What Cuearr is stays fixed: a small self-hosted service that turns image+CUE lossless albums into verified, tagged tracks and hands them to Lidarr and the media server without manual steps. No library UI, no cloud, no new installers, no format work without a request. The batches below were checked against `main` so nothing already shipped is listed again: webhook notifications, Prometheus `/api/v1/metrics`, Plex refresh, the Lidarr import connector, multi-arch images, Helm, and the Proxmox script already exist.

- **B7 makes the current promise durable enough for `v1.0.0`.** Upgrades must never lose the queue ([#39](https://github.com/marcatos/cuearr/issues/39)); "supported" must be a measured corpus, not prose ([#40](https://github.com/marcatos/cuearr/issues/40)); the image must be built with a supported, verifiable toolchain ([#41](https://github.com/marcatos/cuearr/issues/41)); Unraid users must find it where they look ([#42](https://github.com/marcatos/cuearr/issues/42)).
- **B8 closes the remaining manual steps in the zero-touch loop, only on demand.** Blocked CUE releases found from Lidarr's queue when no webhook fired ([#43](https://github.com/marcatos/cuearr/issues/43)); Jellyfin and Navidrome get the same single refresh call Plex gets ([#44](https://github.com/marcatos/cuearr/issues/44)); FLACs with an embedded CUE sheet stop being ignored ([#45](https://github.com/marcatos/cuearr/issues/45)). An item starts when a user or tester asks for it, per the strategy rule.

## B9 — Archive fidelity & operator ergonomics (shipped in v0.12.0)

Checked against `main` before listing: there was no preflight CLI, no offline support bundle (only the online `GET /api/v1/diagnostics`), no PCM-level split proof (verification is count, decode, duration and sample count), and publish moves only track files. Everything stays on mission: the same image+CUE → verified tracks → Lidarr/media server loop, no library UI, no cloud.

1. **`cuearr check <dir>`** — read-only preflight (detection, encoding, policies, header, pregap, output names, disc collision), `--json`, exit codes 0/1/2. **Implemented in v0.12.0.**
2. **Bit-exact split proof** — PCM checksum of the published tracks equals the source image range; mismatch fails before publish. Strengthens "completed means verified". **Implemented in v0.12.0:** streamed SHA-256 of decoded PCM inside split verification (WAV read in Go, FLAC via `flac -d --force-raw-format`), dropped HTOA pregap skipped, `ErrPCMMismatch` before publish, `cuearr_verify_pcm_mismatches_total`, `pcm_verified=true sha256=…` in the job log and `pcm_sha256` / `pcm_verified` in `.cuearr-publication.json`; the 91-case corpus (now seeded noise instead of silence) passes with the proof on.
3. **`cuearr support-bundle`** — offline, read-only, redacted archive (versions, schema, redacted settings, recent failed attempts, mount checks) for bug reports when the server is down. **Implemented in v0.12.0:** `--db`, `--out`, `--recent`, SQLite `mode=ro`, `summary.json` / `settings.redacted.json` / `env.redacted.json` / `jobs-summary.json`, shared redaction helpers in `internal/domain/redact.go`, sentinel-secret test in `cmd/cuearr/support_bundle_test.go`; `SECURITY.md` and `CONTRIBUTING.md` tell bug reporters to attach the bundle. **Shipped in v0.13.0:** `mounts.json` (data/output/watch folders: exists, readable/writable via `access(2)` without writing, free space, warnings) and `--album <job id>` (`album.json` with attempts, output folder name and a redacted 200-line log tail).
4. **Opt-in sidecar artwork & rip logs** — allow-listed `cover/folder.jpg`, `*.log`, `*.accurip` published atomically with the tracks; off by default; demand-gated. **Implemented in v0.12.0:** `copy_sidecar_assets` setting (API + web UI, off by default), non-recursive allowlist with 25 MiB / 5 MiB caps and JPEG/PNG signature check, `os.Lstat` + same-file check (symlinks, directories, dot-files, devices, FIFOs skipped), copied into staging and moved inside the atomic publish rename, never overwrites a track or the manifest, listed in the job log and manifest `sidecars`. Unit tests in `internal/app/sidecar_test.go`, e2e in `internal/app/e2e_sidecar_test.go`. **Shipped in v0.13.0:** four corpus `sidecar` cases (artwork + log, fake cover, `.accurip`/`RIP.LOG` vs `.m3u`/`.txt`, hidden dot-files) and a read-only sidecar preview in `cuearr check` (`app.PreviewSidecars`, same rules as publish). Still open: live Lidarr import check with sidecars.

Considered and left out: ReplayGain tagging (tag editing beyond CUE metadata, deferred by strategy); any library browser; cloud lookups (MusicBrainz/AccurateRip network calls).

Issue bodies ready for `gh` as `marcatos`: `/workspace/cuearr-b5/b9-issues.json`.

## B10 — Next horizon (items 1–4 implemented or partly implemented, shipped in v0.12.0)

Checked against `main` (after B9) before listing, so nothing here exists yet:

- Tags: `internal/adapters/audio/metaflac` writes only `TITLE`, `ARTIST`, `ALBUMARTIST`, `ALBUM`, `TRACKNUMBER`, `DATE` (`ports.TrackTags` has no disc field). `REM DISCNUMBER` is parsed and used for `1-01`-style file names and the disc-collision check, but no `DISCNUMBER`/`DISCTOTAL`/`TRACKTOTAL` tag is written, and sibling per-disc folders (CD1/, CD2/ each with its own CUE) are refused with `ErrDiscCollision` instead of grouped. *(Baseline before B9/B10; tags shipped in v0.12.0, folder grouping in v0.13.0.)*
- Webhook (`internal/adapters/notify/webhook.go`): plain JSON POST, one try plus two retries on network errors/5xx; no signature, no delivery id, no delivery counter in `/api/v1/metrics`, nothing about failed deliveries in diagnostics (only a log line).
- Release (`.github/workflows/release.yml`): cross-compiles linux amd64/arm64, darwin and windows and attests them, but never runs a binary; only the Docker image is executed in CI (`cuearr healthcheck`).
- Embedded CUE (#45) is FLAC-only: `IsEmbeddedCuePath` and detection look at `.flac`; a WavPack image with an APEv2 `Cuesheet` tag and no sidecar `.cue` is ignored.

1. **Multi-disc box sets: `DISCNUMBER`/`DISCTOTAL` tags and folder grouping** — write `DISCNUMBER`, `DISCTOTAL` (and `TRACKTOTAL` per disc) from `REM DISCNUMBER` / `REM TOTALDISCS` and multi-`FILE` sheets, so Lidarr and media servers see one album; then let sibling per-disc folders publish into one album folder disc by disc (a disc replaces only its own tracks, the manifest records discs) instead of `ErrDiscCollision`. Strategy: multi-disc is named corpus growth, and CUE metadata is part of the importability promise. **Tags implemented in v0.12.0:** shared domain derivation (`internal/domain/disc.go`) used by the scanner, `cuearr check` and the tagger; `CD2`/`Disc 2`/`CD 2 of 3` markers in the title, file or folder; one-FILE-per-track sheets are not discs. **Folder grouping shipped in v0.13.0:** sibling disc folders publish into one album folder disc by disc; the kept discs are hard-linked (copy fallback) into the publish directory before the same atomic swap, a disc replaces only its own tracks, `.cuearr-publication.json` gains `discs` (disc, job, files, PCM proof) and `disc_total` (older manifests are read from their `1-01` names), publications into one folder are serialised, a trailing title marker for the same disc (`Album (CD2)`) is dropped from the `ALBUM` tag and folder name, and `cuearr check --out` previews the join (`joins_discs`). `ErrDiscCollision` now only refuses discs whose sheets disagree on the disc total. Unit tests in `internal/app/discjoin_test.go`, `internal/domain/disc_title_test.go`, e2e `TestE2E_RunJobGroupsSiblingDiscFoldersIntoOneAlbum`, corpus `layout-sibling-disc-group`, `layout-sibling-disc-title-marker`, `layout-sibling-three-discs`, `layout-sibling-disc-total-mismatch`. **Live Lidarr import proven on 2026-12-14** ([report](lidarr-multidisc-proof-2026-12-14.md)): Lidarr 3.1.6 imported both discs of a grouped CD1/CD2 box set (26 tracks) into one album, and a re-rip of disc 1 left disc 2 byte-identical. The run found that disc jobs asked Lidarr to import a partial folder, which Lidarr refuses ("Has missing tracks"). Fixed on `main`: automatic imports wait for the last disc, and the other disc jobs are marked imported with it.
2. **Signed webhooks and delivery diagnostics** — optional write-only `webhook_secret`; when set, every POST carries `X-Cuearr-Timestamp`, `X-Cuearr-Delivery` and `X-Cuearr-Signature: sha256=<HMAC-SHA256(timestamp.body)>`; `cuearr_webhook_deliveries_total{event,result}` in metrics and the last failed deliveries (event, job, status code, attempts, time; URL query redacted) in diagnostics and the support bundle. No persistent outbox: a notice that fails all attempts stays a logged, counted failure. **Implemented in v0.12.0.** The failure list is in `/api/v1/diagnostics` only. The offline support bundle cannot see in-memory failures.
3. **Release binary smoke matrix** — before `release` publishes assets, run each built binary on a native runner (linux amd64, linux arm64, windows amd64; darwin when a runner is available): `cuearr version` prints the tag, `cuearr check` on a generated fixture exits `0` (and `1` on a broken sheet), `cuearr serve` starts on a temp data dir and `cuearr healthcheck` passes, `cuearr support-bundle` on that database exits `0` with no secret. Same job on pull requests that touch `release.yml` or `cmd/`. **Implemented in `release.yml` (`smoke` job, `scripts/smoke_binary.sh`, which also runs on Windows through Git Bash).** Not run on GitHub yet: needs a test tag or PR; darwin is not smoke-tested.
4. **WavPack (`.wv`) embedded CUE sheets (demand-gated)** — pure-Go APEv2 tag reader for the `Cuesheet` item at the end of a `.wv` file, same rules as #45 (no sidecar `.cue`, exactly one image, ≥2 audio tracks, sidecar wins, sheet materialised in staging, fingerprint covers it), decoded through the existing ffmpeg path and proven by the bit-exact check. Starts only when a user or tester asks (strategy: formats only on repeated demand). **Implemented in v0.12.0:** `internal/domain/apecue.go` reads the APEv2 footer at EOF or before a trailing ID3v1 tag (version 2000, case-insensitive `Cuesheet` key, UTF-8 or text-only binary item, tag capped at 16 MiB and checked against the file size and item count), used by the scanner, the watcher walk and `cuearr check` (`source: embedded-apev2`). Unit tests with synthetic footers plus a fuzz target, a real `wavpack -w Cuesheet=@…` e2e, and corpus cases `embed-apev2-wavpack-multitrack` / `embed-apev2-single-track` (bit-exact PCM check on).

Considered and left out: ReplayGain and other tag editing beyond CUE metadata (deferred by strategy); AccurateRip/CTDB network lookups (cloud); a persistent webhook outbox with replay UI (more state than the problem needs); APE (`.ape`) embedded sheets until WavPack shows demand.

Issue bodies ready for `gh` as `marcatos`: `/workspace/cuearr-b5/b10-issues.json` (script `create-b10-issues.sh`).

## Work order inside B3 (reference)

1. [#23](https://github.com/marcatos/cuearr/issues/23) cohort + onboarding gate  
2. [#24](https://github.com/marcatos/cuearr/issues/24) first-album tracking  
3. [#25](https://github.com/marcatos/cuearr/issues/25) biweekly maintainer summary  

## B2 reference (done)

1. [#19](https://github.com/marcatos/cuearr/issues/19) staging + atomic publish  
2. [#20](https://github.com/marcatos/cuearr/issues/20) no partial publish on failure  
3. [#21](https://github.com/marcatos/cuearr/issues/21) retry / restart without false `completed`  
4. [#22](https://github.com/marcatos/cuearr/issues/22) recovery for stuck `running` jobs  

See [`file-reliability.md`](file-reliability.md).

## B1 reference (done)

1. [#15](https://github.com/marcatos/cuearr/issues/15) verified `completed` + tags  
2. [#16](https://github.com/marcatos/cuearr/issues/16) mandatory CI synthetic split  
3. [#14](https://github.com/marcatos/cuearr/issues/14) Docker smoke checklist (executable)  
4. [#17](https://github.com/marcatos/cuearr/issues/17) Lidarr/Plex demo path  
5. [#18](https://github.com/marcatos/cuearr/issues/18) compatibility matrix  

## Deferred by strategy

- Native Go engine → [#10](https://github.com/marcatos/cuearr/issues/10) (only with evidence of blocked adoption/correctness)  
- Library management, tag editing beyond CUE metadata, transcoding to lossy formats, hosted/cloud services  
- Broad new installers, cloud, full library UI — out of scope
