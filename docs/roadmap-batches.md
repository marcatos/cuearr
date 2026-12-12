# Cuearr — roadmap batches

Canonical strategy: [`product-strategy-2026-09-10.md`](product-strategy-2026-09-10.md)  
Tracker: [GitHub Issues](https://github.com/marcatos/cuearr/issues) · [**Cuearr Roadmap** project](https://github.com/users/marcatos/projects/1) · [Milestones](https://github.com/marcatos/cuearr/milestones) · at most **three active** priorities at a time.

Filter by label: [`batch:b1`](https://github.com/marcatos/cuearr/labels/batch%3Ab1) … [`batch:b9`](https://github.com/marcatos/cuearr/labels/batch%3Ab9).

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

## Active priorities (now)

**B7 — v1.0 production readiness & distribution** (code complete on `main`, unreleased; two manual gates left before `v1.0.0`):

1. [#39](https://github.com/marcatos/cuearr/issues/39) upgrade and compatibility gate — **in CI**: a fixture per released schema restored and migrated (`testdata/schemas/`), the [v1 compatibility contract](compatibility.md), the [soak harness](soak.md) fast mode. **Left:** the 7-day soak on a test host.
2. ~~[#40](https://github.com/marcatos/cuearr/issues/40) declared corpus of ≥50 synthetic cases with a pass-rate report~~ — **done in v0.11.0**: 83 cases (91 on `main` with the embedded-CUE cases), CI job `corpus` gates zero false `completed` and ≥95% ([report](corpus-report.md)).
3. ~~[#41](https://github.com/marcatos/cuearr/issues/41) supported Go toolchain, digest-pinned bases, SBOM/provenance, `govulncheck`~~ — **done in v0.11.0**: Go 1.27.5 from `go.mod`, digest-pinned trixie bases with Dependabot, `govulncheck` clean, SBOM + provenance + GitHub attestations ([releasing](releasing.md#supply-chain-sbom-and-provenance)).
4. [#42](https://github.com/marcatos/cuearr/issues/42) Unraid Community Applications — **template validated in CI** with a [submission checklist](unraid-ca-submission.md). **Left:** the CA submission and one install from CA.

**B8 — Operator experience & media ecosystem** (implemented on `main`, unreleased, tested against fake servers and synthetic FLACs; each still needs its live proof):

1. [#43](https://github.com/marcatos/cuearr/issues/43) Lidarr queue poller (`lidarr_queue_poll_interval_sec`, off by default). **Left:** one live run on the Lidarr test instance.
2. [#44](https://github.com/marcatos/cuearr/issues/44) Jellyfin and Navidrome refresh after import ([media servers](media-servers.md)). Settings **Test** buttons per server are on `main` (`POST /api/v1/jellyfin/test`, `/api/v1/navidrome/test`). **Left:** one live check per server on an isolated instance.
3. [#45](https://github.com/marcatos/cuearr/issues/45) FLACs with an embedded CUE sheet ([corpus policies](corpus-policies.md)); the CI e2e splits a `CUESHEET` block and a `CUESHEET` tag fixture. The declared corpus now has 8 `embedded` cases (tag, block, tag+block, sidecar wins, accents/CRLF; plain FLAC, one-track sheet and data track rejected). **Left:** a real foobar2000/EAC rip.

**Completed:** **B1**–**B6**. B5 closed with v0.10.4: explicit corpus rules for UTF-16 sheets, data tracks, inter-track gaps, `PREGAP`/`POSTGAP`, and sibling disc folders ([corpus policies](corpus-policies.md)); a tested backup → restore → migrate path ([SQLite backup](sqlite-backup.md)); Unraid 7.4.0 Pro verified with `--user 99:100`; a native Docker `HEALTHCHECK`. Lidarr Path C has one live proof. Plex playback does not.

## Post-B5 direction (B7–B8)

What Cuearr is stays fixed: a small self-hosted service that turns image+CUE lossless albums into verified, tagged tracks and hands them to Lidarr and the media server without manual steps. No library UI, no cloud, no new installers, no format work without a request. The batches below were checked against `main` so nothing already shipped is listed again: webhook notifications, Prometheus `/api/v1/metrics`, Plex refresh, the Lidarr import connector, multi-arch images, Helm, and the Proxmox script already exist.

- **B7 makes the current promise durable enough for `v1.0.0`.** Upgrades must never lose the queue ([#39](https://github.com/marcatos/cuearr/issues/39)); "supported" must be a measured corpus, not prose ([#40](https://github.com/marcatos/cuearr/issues/40)); the image must be built with a supported, verifiable toolchain ([#41](https://github.com/marcatos/cuearr/issues/41)); Unraid users must find it where they look ([#42](https://github.com/marcatos/cuearr/issues/42)).
- **B8 closes the remaining manual steps in the zero-touch loop, only on demand.** Blocked CUE releases found from Lidarr's queue when no webhook fired ([#43](https://github.com/marcatos/cuearr/issues/43)); Jellyfin and Navidrome get the same single refresh call Plex gets ([#44](https://github.com/marcatos/cuearr/issues/44)); FLACs with an embedded CUE sheet stop being ignored ([#45](https://github.com/marcatos/cuearr/issues/45)). An item starts when a user or tester asks for it, per the strategy rule.

## B9 — Archive fidelity & operator ergonomics (implemented on `main`, unreleased)

Checked against `main` before listing: there was no preflight CLI, no offline support bundle (only the online `GET /api/v1/diagnostics`), no PCM-level split proof (verification is count, decode, duration and sample count), and publish moves only track files. Everything stays on mission: the same image+CUE → verified tracks → Lidarr/media server loop, no library UI, no cloud.

1. **`cuearr check <dir>`** — read-only preflight (detection, encoding, policies, header, pregap, output names, disc collision), `--json`, exit codes 0/1/2. **Implemented on `main` (unreleased).**
2. **Bit-exact split proof** — PCM checksum of the published tracks equals the source image range; mismatch fails before publish. Strengthens "completed means verified". **Implemented on `main` (unreleased):** streamed SHA-256 of decoded PCM inside split verification (WAV read in Go, FLAC via `flac -d --force-raw-format`), dropped HTOA pregap skipped, `ErrPCMMismatch` before publish, `cuearr_verify_pcm_mismatches_total`, `pcm_verified=true sha256=…` in the job log and `pcm_sha256` / `pcm_verified` in `.cuearr-publication.json`; the 91-case corpus (now seeded noise instead of silence) passes with the proof on.
3. **`cuearr support-bundle`** — offline, read-only, redacted archive (versions, schema, redacted settings, recent failed attempts, mount checks) for bug reports when the server is down. **Implemented on `main` (unreleased):** `--db`, `--out`, `--recent`, SQLite `mode=ro`, `summary.json` / `settings.redacted.json` / `env.redacted.json` / `jobs-summary.json`, shared redaction helpers in `internal/domain/redact.go`, sentinel-secret test in `cmd/cuearr/support_bundle_test.go`; `SECURITY.md` and `CONTRIBUTING.md` tell bug reporters to attach the bundle. Mount checks and `--album` check output are still open.
4. **Opt-in sidecar artwork & rip logs** — allow-listed `cover/folder.jpg`, `*.log`, `*.accurip` published atomically with the tracks; off by default; demand-gated. **Implemented on `main` (unreleased):** `copy_sidecar_assets` setting (API + web UI, off by default), non-recursive allowlist with 25 MiB / 5 MiB caps and JPEG/PNG signature check, `os.Lstat` + same-file check (symlinks, directories, dot-files, devices, FIFOs skipped), copied into staging and moved inside the atomic publish rename, never overwrites a track or the manifest, listed in the job log and manifest `sidecars`. Unit tests in `internal/app/sidecar_test.go`, e2e in `internal/app/e2e_sidecar_test.go`. Still open: corpus cases with sidecars, `cuearr check` preview, live Lidarr import check.

Considered and left out: ReplayGain tagging (tag editing beyond CUE metadata, deferred by strategy); any library browser; cloud lookups (MusicBrainz/AccurateRip network calls).

Issue bodies ready for `gh` as `marcatos`: `/workspace/cuearr-b5/b9-issues.json`.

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
