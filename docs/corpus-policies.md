# Corpus policies

These are the albums the current tree accepts or rejects. The published release is v0.13.0; behavior listed in the changelog under Unreleased is on `main` and not in that image yet. 16-bit 44.1 kHz stereo is split with shntool. Every other layout uses `flac` sample offsets. The native Go engine stays unimplemented ([#10](https://github.com/marcatos/cuearr/issues/10)).

## Accepted

| Case | Behavior |
|---|---|
| One `FILE`, FLAC image, one `.cue` | Split, verify, publish |
| One `FILE`, WAV, APE, or WavPack image, one `.cue` | 16-bit 44.1 kHz stereo is split by shntool. Every other sample rate or bit depth is split with `flac --skip/--until` using sample offsets: one CUE frame is 1/75 second. Extensible PCM is read directly. More than two channels must be WAVE_FORMAT_EXTENSIBLE. APE and WavPack are decoded to FLAC with ffmpeg first |
| UTF-8 titles, performers, and album names, including a UTF-8 BOM | Kept in tags and filenames. `/ \ : * ? " < > \|` and control characters become spaces. A sheet that is not UTF-8 is read as Shift-JIS when the bytes are Shift-JIS pairs, and as Windows-1252 otherwise |
| UTF-16 LE or BE sheet with a byte order mark (EAC and foobar2000 "Unicode" CUE) | Converted to UTF-8, then parsed like any other sheet |
| One track in a `FILE`, with only `INDEX 01 00:00:00` | The whole image is encoded to one FLAC. shntool is not asked to cut it |
| `INDEX 00` before the first `INDEX 01` (pregap / HTOA) | Dropped by default: track length starts at `INDEX 01`. Settings **Keep pregap audio as track 0** publishes it as track 0 titled Pregap |
| `INDEX 00` on track 2 or later (inter-track gap) | Gaps appended: the gap stays at the end of the previous track. Every cut is at `INDEX 01`, with shntool and with sample offsets. Keep pregap does not turn it into a track |
| `PREGAP`, `POSTGAP`, `INDEX 02`+, `ISRC`, `FLAGS`, `CATALOG` | Ignored. `PREGAP` and `POSTGAP` describe silence that is not in the audio file, so nothing is cut or inserted |
| `REM DATE` with a four-digit year | Album folder is `Artist - Album (Year)` |
| No `REM DATE` | Album folder is `Artist - Album` |
| Album `PERFORMER` set | That name is the artist folder component |
| Album `PERFORMER` empty, every named track shares one performer | That performer is used |
| Album `PERFORMER` empty, track performers differ | Artist component is `Various Artists` |
| `REM DISCNUMBER` on a single image | One album folder. Track files are `D-NN - Title.flac` |
| Several `FILE` lines, each a basename in the album folder | Each image is split. Tracks land in the same `Artist - Album (Year)` folder. Disc numbers come from `REM DISCNUMBER`, or from the file order when that tag is absent |
| Discs in sibling folders (`CD1/`, `CD2/`, `Disc 2`, `CD 2 of 3`), one CUE each, with `REM DISCNUMBER` or a disc marker in the folder, file or title | Each folder is its own job and all discs are **grouped into one album folder** `Artist - Album (Year)`: the first disc publishes it, each later disc joins it and replaces only its own tracks (a re-rip or retry of disc 1 replaces disc 1, disc 2 stays). The tracks already there are hard-linked (copied where links are unsupported) into the new folder before the same atomic swap, so the album is never half-visible. `.cuearr-publication.json` records every disc (`discs`: disc, job, files, PCM proof) and `disc_total`. A trailing disc marker in the album `TITLE` (`Album (CD2)`, `Album - Disc 2 of 3`) that names the sheet's disc is dropped from the `ALBUM` tag and the folder name, so every disc lands in the same folder. Tracks Lidarr already imported are not brought back. A sheet without disc numbers still replaces the folder. In-place mode (setting `in_place`) publishes next to each image and does not group |
| A `FILE` basename that contains `..` but no separator (`Live... at X.flac`) | Accepted. The name is one path segment |
| Windows reserved names (`CON`, `AUX`, `COM1`, …) | A trailing `_` is added so the file can be created |
| No `.cue` in the folder, exactly one lossless image, which is a FLAC with an embedded sheet (`CUESHEET` Vorbis comment from foobar2000/EAC, or a `CUESHEET` metadata block) and at least two audio tracks | Split like a sidecar album. The tag wins over the block because only the tag has titles; a block-only sheet gets album artist/title/date from the Vorbis comments and track titles `Track NN`. Every `FILE` line is rewritten to the FLAC's name, and the sheet is written to the job's staging folder (`embedded.cue`); the watch folder is never written. The fingerprint includes the embedded sheet bytes, so an edited tag queues the album again |
| No `.cue`, exactly one lossless image, which is a WavPack (`.wv`) with an APEv2 `Cuesheet` item (key case-insensitive, UTF-8) and at least two audio tracks (B10-4) | Same rules as the FLAC row above; the image is decoded to FLAC with ffmpeg and the PCM proof applies. The APEv2 footer is read at EOF or before a trailing ID3v1 tag; only version 2000 is accepted and the tag is capped at 16 MiB, so a corrupt footer is rejected without reading the audio |
| A sidecar `.cue` next to a FLAC or WavPack that also has an embedded sheet | The sidecar is used; the embedded sheet is ignored, so the album is queued once |

The published directory is one leaf, `Artist - Album` or `Artist - Album (Year)`, because Lidarr's download scanner reads the leaf that way.

## Rejected

| Case | Result |
|---|---|
| A `FILE` name that is a path (`disc1/album.flac`, `../other.flac`, or a name that is only `..`) | Rejected. The audio file must sit next to the CUE sheet. Dots inside a basename are kept |
| A named `FILE` that is not in the album folder | Rejected before the job is queued |
| A second `.cue` beside the image | Rejected at detection |
| A `TRACK` that is not `AUDIO` (`MODE1/2352`, `MODE2/2352`, `CDG`, …): enhanced or mixed-mode CD | Rejected at detection: `cue sheet has a data track; cuearr splits AUDIO tracks only` |
| UTF-16 without a byte order mark (NUL bytes after decoding) | Rejected at detection with a message to save the sheet as UTF-8 or UTF-16 with BOM |
| `REM DISCNUMBER` that is not a positive integer | Rejected at detection: `invalid REM DISCNUMBER` |
| Discs in sibling folders that belong to different box sets: the published discs and the incoming sheet disagree on the disc total, or a disc number is beyond the other side's total | The job fails before the split with `album folder already holds another disc of this album`; the published discs are left alone |
| WAV, APE, or WavPack that ffmpeg cannot decode | The job fails. The Docker image and the LXC script install ffmpeg |
| No album title, or no artist on the album and no track performer | No `Artist - Album` folder; the job keeps the collision-safe fallback name |
| Native engine selected | HTTP 400, not implemented |
| Embedded sheet with one audio track, or a FLAC/WavPack without any embedded sheet | Not an album: ignored like a folder without a `.cue` (debug log only). A normal single-track FLAC or WavPack is never split |
| Embedded sheet with a data track | Rejected at detection: `cue sheet has a data track; cuearr splits AUDIO tracks only` |
| Embedded `CUESHEET` tag naming more than one `FILE`, or a folder with more than one lossless image and no `.cue` | Not an album (`image file not found`) |

Names longer than 80 characters are truncated.

## Declared corpus

The rows above are also a declared corpus: [testdata/corpus/manifest.yaml](../testdata/corpus/manifest.yaml) lists 103 synthetic, shareable cases (76 `expect: completed`, 27 `expect: rejected`) covering UTF-8/BOM/UTF-16/Shift-JIS/Windows-1252/Latin-1 sheets, CR/CRLF/mixed line endings, CJK, Hangul, emoji, forbidden and reserved names, `REM DATE`/`GENRE`/`DISCNUMBER`, pregap drop/keep on the shntool and sample-offset paths, inter-track gaps, `PREGAP`/`POSTGAP`/`INDEX 02`, 16/24-bit WAV at 44.1 to 192 kHz, mono and 5.1, FLAC and WavPack images, FLAC images with an embedded `CUESHEET` tag, block or both (plus sidecar-wins, single-track and data-track rejections, and a plain FLAC without any sheet), WavPack images with an APEv2 `Cuesheet`, box-set disc tags (`REM DISCNUMBER 2/3`, `CD2` and `Disc 3 of 3` folders), sidecar artwork/log copying (a fake `cover.jpg` script, `.m3u`/`.txt` files and hidden dot-files that are skipped, `.accurip` and upper-case `RIP.LOG` that are copied), single-track, 99-track and multi-`FILE` sheets, sibling disc folders grouped into one album (`REM DISCNUMBER`, title markers `(CD1)`/`(CD2)`, three `CD n of 3` folders) or refused when the disc totals disagree, data tracks, path traversal, missing or undecodable images and malformed sheets. Every image is generated silence; no copyrighted audio.

Each case declares `expect` and, for completed cases, the track count, album folder, file names and some tags. The runner ([internal/corpus/corpus_test.go](../internal/corpus/corpus_test.go)) feeds every case through `app.ScanDir` on a real SQLite store and `JobRunner.RunJob` with the production adapters (shntool, flac sample splitter, ffmpeg, metaflac, file-safety preflight):

```bash
sudo apt-get install -y shntool flac ffmpeg wavpack   # wavpack also provides wvtag
CUEARR_CORPUS_REPORT=docs/corpus-report.md go test -tags corpus -count=1 -v ./internal/corpus
```

The CI job `corpus` writes the pass-rate table to the job summary and fails on any false `completed` (a declared rejection that completed), on a pass rate under 95% for `expect: completed` cases, or when the committed [corpus report](corpus-report.md) is stale. `go test ./...` without the tag still validates the manifest (at least 50 cases, unique ids, one expectation each). Embedded-CUE cases set `embed: tag|block|both|none` (the sheet goes into the first FLAC with `metaflac`, no sidecar unless `keep_sidecar: true`), optionally `embed_cue` (a different embedded sheet) and `embed_tags` (Vorbis comments); `embed: apev2` writes the sheet into a first `wv` image with `wvtag`. Sidecar cases set `copy_sidecars: true`, binary fixtures in `extra_base64`, and list files that must be published byte-identical (`sidecars`) or must not appear (`absent`). An empty value under `tags` asserts the tag is absent. APE has no case: there is no free encoder on the CI image; it uses the same ffmpeg decode path as WavPack.

Every reproducible bug report adds a case. The first run found three: CR-only sheets were not parsed, Latin-1 accents such as `ção` were misread as Shift-JIS, and a 16-bit 44.1 kHz image with an HTOA pregap failed under the default drop mode because shntool wrote an extra pregap file. All three are fixed.

## Tests

Each row has an automated test. The classes added for #28 are in `internal/domain/corpus_policy_test.go` (UTF-16 with and without BOM, data tracks, `PREGAP`/`POSTGAP`, inter-track gaps, invalid disc numbers), `internal/app/disccollision_test.go`, `internal/app/disccollision_run_test.go` and `internal/app/discjoin_test.go` (sibling disc folders, grouping, re-rips, pre-grouping manifests, Lidarr-emptied tracks, the copy fallback). Earlier rows are covered by `internal/domain/cue_encoding_test.go`, `pregap_test.go`, `cue_test.go`, `album_test.go`, `filename_test.go`, and the end-to-end split tests in `internal/app`.
