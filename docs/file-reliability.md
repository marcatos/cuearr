# File reliability (batch B2)

B2 hardens the split pipeline so Lidarr never sees half-written albums and job status stays honest across retries and restarts.

## Staging and publish

Each job writes tracks under `{out_dir}/.cuearr-staging/{job_id}/` (or beside the source image when **in-place**). After split, timing verification and the bit-exact PCM proof (decoded track PCM joined in order must hash to the source image range; a mismatch fails the job here), `PublishTracks` moves files into the final album directory with `os.Rename` (atomic on the same filesystem). Staging is removed only after a successful publish; failures leave the watch folder without new partial tracks in the album path.

Every published album holds `.cuearr-publication.json`, written inside the temporary publish folder before the rename: `job_id`, `files` (the tracks), `pcm_sha256` (the verified PCM digest when the album has one source image), `pcm_verified` (`[{source, pcm_sha256}]`, one entry per source image) and, when sidecar copying is on, `sidecars`. A disc-numbered album also records `disc_total` (when known) and `discs`: one `{disc, job_id, files, pcm_verified}` entry per disc, so sibling disc folders grouped into one album folder keep track of which job published which disc; `files` always lists every track in the folder. Startup recovery reads `job_id` and `files`; multi-disc grouping reads `discs` (or, for an older manifest, the `1-01`-style names in `files`) and `disc_total`; sidecars are never counted as tracks.

With `copy_sidecar_assets` on (off by default), allow-listed artwork and rip logs from the source folder are copied into `{staging}/.cuearr-sidecars/` after verification and moved into the publish folder together with the tracks, so they share the same all-or-nothing rename. Only regular files pass (`os.Lstat`, then the opened file must be the same file); symlinks, unselected directories, dot-files, devices and FIFOs are skipped, and a sidecar name that already exists in the album is never overwritten. See [settings](settings.md).

See `internal/app/publish.go`, `internal/app/sidecar.go` and the `RunJob` flow in `internal/app/run.go`.

## Retries and restart

Failed attempts increment `attempt_count` and re-queue until `max_attempts` (settings). A job is marked `completed` only after publish and DB update succeed — not when split alone succeeds. On worker start, `RecoverRunning` re-queues jobs left in `running` from a crash.

## Fingerprint

Enqueue idempotency uses a content-aware fingerprint ([`fingerprint.md`](fingerprint.md)): same paths with changed image bytes produce a new job. Album output subdirectories prefer the fingerprint as a collision-safe key (`albumOutputKey` in `run.go`).

## Issues

[#19](https://github.com/marcatos/cuearr/issues/19)–[#22](https://github.com/marcatos/cuearr/issues/22) · milestone [M2](https://github.com/marcatos/cuearr/milestone/2) · roadmap [`roadmap-batches.md`](roadmap-batches.md)
