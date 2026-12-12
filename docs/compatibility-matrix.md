# Compatibility matrix (verified only)

**Corpus result:** the declared corpus ([manifest](../testdata/corpus/manifest.yaml), [policies](corpus-policies.md#declared-corpus)) is run by the CI job `corpus`; its latest pass rate is in [corpus-report.md](corpus-report.md). Those case-level results replace hand-written format claims.

Rows are included only when backed by automated tests or the documented Docker smoke workflow in this repo. **No live Lidarr or Plex runs** are claimed here unless noted.

| Scenario | Input | Engine / trigger | Verification | Evidence |
|----------|--------|------------------|--------------|----------|
| Synthetic album split | `testdata/e2e_album` (`album.flac` + `album.cue`, 2 tracks) | `shntool` via `JobRunner.RunJob` | Exactly 2 output FLACs; each decodes; duration 3s ±100ms; tags TITLE/ARTIST/ALBUM/TRACKNUMBER match fixture | `go test ./internal/app -run TestE2E_RunJobSplitsVerifiesAndTagsFixture` ([`e2e_split_test.go`](../internal/app/e2e_split_test.go)); enforced when `CUEARR_REQUIRE_SHNTOOL=1` in CI |
| Synthetic WAV album split | `testdata/e2e_album_wav` (`album.wav` PCM + `album.cue`, 2 tracks) | `shntool -o flac` via `JobRunner.RunJob` | WAV header supplies source duration; exactly 2 output FLACs pass metaflac decode/duration/tag verification | `go test ./internal/app -run TestE2E_RunJobSplitsWAVSourceToVerifiedFLACs` ([`e2e_split_test.go`](../internal/app/e2e_split_test.go)); enforced when `CUEARR_REQUIRE_SHNTOOL=1` in CI |
| Watch folder (Docker) | Synthetic fixture copied to `deploy/docker/watch/smoke_album` | Filesystem watcher + container `shntool` | `/api/v1/health` ok; job `completed`; ≥2 FLACs under bind-mounted `out/` | GitHub Actions [run 48550641879](https://github.com/marcatos/cuearr/actions/runs/48550641879) on 2026-12-10, conclusion **success**, commit `5baea9897b`, event `push` (same job as [`workflow_dispatch`](docker-smoke.md)). Health ok, one job `completed`, at least two FLACs under `out/`. That was the first Actions execution of this workflow. The job makes `watch` and `out` writable by container uid 1000 before compose starts. |
| Lidarr Connect payload | JSON `{"environment":{"DownloadPath":"/album/dir"}}` | `POST /api/v1/hooks/lidarr` + `X-Api-Key` | HTTP 201; scan path `/album/dir`; `job_id` + `created: true` | `TestHandleLidarrHook` ([`lidarr_test.go`](../internal/adapters/http/lidarr_test.go)) |
| Lidarr path extraction | Various webhook/script JSON shapes (`DownloadPath`, `trackFiles[].path`, `Lidarr_AddedTrackPaths`, etc.) | Parser only (unit tests) | Correct path or expected error | `TestExtractLidarrScanPath`, `TestLidarrDirForScan` ([`lidarr_test.go`](../internal/adapters/http/lidarr_test.go)) |
| Custom script contract | JSON body `{"path":"<album-dir>"}` | Same hook as Connect | Same handler as webhook top-level `path` | [`scripts/lidarr-custom-script.sh`](../scripts/lidarr-custom-script.sh) + path key order in [`lidarr.go`](../internal/adapters/http/lidarr.go) |
| Lidarr import request | Completed Cuearr job with mapped `/out` path | Opt-in `DownloadedAlbumsScan` request to Lidarr `/api/v1/command` | Correct command/path payload; success/failure import state is separate from completed split state; API key errors are redacted | `TestClientRequestImportMapsPath`, `TestImportService_AfterSplitCompleteRequestsEnabledImport`, `TestImportService_ImportFailureKeepsSplitCompleted` ([`client_test.go`](../internal/adapters/lidarr/client_test.go), [`import_test.go`](../internal/app/import_test.go)) |

## Not verified (documented separately)

| Scenario | Status |
|----------|--------|
| Live Lidarr download → webhook → import from `/out` | **Not run in CI.** One homelab Path C import succeeded on 2026-12-10 ([proof](lidarr-pathc-proof-2026-12-10.md)). Configure and validate [Path C](lidarr-plex-demo.md#path-c--cuearr-requests-lidarr-import) on your own Lidarr instance |
| Plex Music track visibility after Lidarr import | **Not run** — validate on your Plex library |
| WavPack+CUE | CI decodes a `wavpack` fixture with ffmpeg and splits it (`TestE2E_RunJobDecodesWavPackBeforeSplit`) when `CUEARR_REQUIRE_SHNTOOL=1`. A `.wv` with an APEv2 `Cuesheet` and no sidecar is covered by `TestE2E_EmbeddedCueWavPackRunJob` and the `embed-apev2-*` corpus cases (B10-4). APE uses the same decode path and has no separate fixture |
| 24-bit/96 kHz, 24-bit/192 kHz, and 16-bit/48 kHz | `flac --skip/--until` at CUE sample offsets (`TestE2E_SampleSplitNonCDRates`) when `CUEARR_REQUIRE_SHNTOOL=1`. Each one-second track has `sample rate` samples. 16-bit 44.1 kHz stereo stays on shntool |
| In-place output, native Go splitter | Not covered by this matrix or deferred ([#10](https://github.com/marcatos/cuearr/issues/10)) |

Tracked: [#18](https://github.com/marcatos/cuearr/issues/18).
