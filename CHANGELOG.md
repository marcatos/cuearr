# Changelog

All notable changes to Cuearr are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.8.1] - 2026-12-11

### Fixed

- The module stays on Go 1.23, which is the toolchain in the release image. The v0.8.0 image build stopped because `go.mod` asked for Go 1.24. That tag is unchanged; this patch publishes the image.
- The release job downloads only the binary artifacts, so a failed image build cannot block the GitHub Release.

### Added

- Login locks for ten minutes after eight failed passwords from the same TCP address.
- Cookie-authenticated POST, PUT, and DELETE require `X-Cuearr-Request: 1`. The web UI sends it. API-key clients do not need it.
- [Reverse proxy](docs/reverse-proxy.md) notes the public health check, the uid 1000 container user, and the session cookie.
- [Checkpoint 2026-12-11](docs/checkpoint-2026-12-11.md) records the 90-day reading: Lidarr Path C is proved, Plex and Unraid are not, and there is no tester cohort yet.

### Added

- CI runs a real shntool split of a two-`FILE` CUE (two tracks on each image). A live run of that shape is recorded in [the 2026-12-11 note](docs/multifile-live-2026-12-11.md).

## [0.8.0] - 2026-12-11

### Added

- CUE text is read as UTF-8 (a BOM is stripped). Bytes that are not UTF-8 are read as Shift-JIS when they form Shift-JIS pairs, and as Windows-1252 otherwise.
- A `FILE` with a single track is encoded to one FLAC. shntool is not asked to cut an index that is only `00:00:00`.

### Changed

- APE and WavPack images are rejected before a split, with a job-page hint. Pregap audio before the first `INDEX 01` is not published as a track. File names stop at 80 characters.
- [Troubleshooting](docs/troubleshooting.md), the [Plex-after-import](docs/plex-after-import.md) flow, and a [beta announcement draft](docs/beta-announcement.md) for the maintainer to post.
- Onboarding names the fixture folder `Cuearr Test - Fixture Album`.

## [0.7.0] - 2026-12-11

### Added

- A CUE sheet with several `FILE` images in the same folder is split into one `Artist - Album (Year)` directory. Each image is verified on its own. Disc numbers come from `REM DISCNUMBER`, or from the order of the `FILE` lines when that tag is absent.
- A missing image, or a `FILE` name that is a path, fails the job with a message that names the file. The job page tells the operator to put every named audio file next to the CUE sheet.

## [0.6.1] - 2026-12-11

### Added

- The dashboard counts Lidarr import outcomes for completed jobs: not requested, waiting, imported, failed, and skipped.

### Changed

- The compatibility matrix points at the 2026-12-10 live Path C proof. That path is still not part of CI.

## [0.6.0] - 2026-12-11

### Added

- GitHub Actions runs the web UI tests (`node --test web/app.test.js`) next to `go test`.
- Lidarr `DownloadedAlbumsScan` is polled until the command finishes. Cuearr records `imported` only when Lidarr reports success.
- Published album folders are `Artist - Album` or `Artist - Album (Year)`, which is the leaf Lidarr's download scanner can parse. Track files are named from the CUE sheet (`NN - Title.flac`).
- Tags written with metaflac include `ALBUMARTIST` and `DATE` when the CUE sheet has them.
- A missing album performer uses the shared track performer, or `Various Artists` when the track performers differ. `REM DISCNUMBER` keeps one album folder and prefixes track files as `D-NN`. Unicode titles are kept. Windows reserved names are rewritten.
- The job page names import states (not requested, waiting on Lidarr, imported, failed, skipped) and offers another request after a skip or failure.
- `cuearr backup` writes a consistent SQLite snapshot. `cuearr restore` checks integrity and refuses a locked database. Opening the database records schema version 1. See [SQLite backup](docs/sqlite-backup.md).
- [Corpus policies](docs/corpus-policies.md) list the albums this version accepts and rejects.
- A live Path C import against Lidarr 3.1.6 is recorded in [the 2026-12-10 proof](docs/lidarr-pathc-proof-2026-12-10.md).

### Fixed

- An import that was skipped or failed can be requested again. Only `imported` is terminal.
- Docker smoke bind-mounts are writable by the container user (uid 1000). The 2026-12-10 smoke run succeeded.
- Audio-tool CI jobs run on `ubuntu-24.04`. `ubuntu-latest` is 26.04 and does not ship `shntool`, `cuetools`, `flac`, `sox`, or `ffmpeg`.

### Changed

- README, onboarding, and the competitive comparison describe this release, including PCM WAV+CUE and the separate Lidarr import state.

[Unreleased]: https://github.com/marcatos/cuearr/compare/v0.8.1...HEAD
[0.8.1]: https://github.com/marcatos/cuearr/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/marcatos/cuearr/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/marcatos/cuearr/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/marcatos/cuearr/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/marcatos/cuearr/compare/v0.5.1...v0.6.0
