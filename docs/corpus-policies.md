# Corpus policies

These are the albums the current tree accepts or rejects. The published release is v0.10.1; behavior listed in the changelog under Unreleased is on `main` and not in that image yet. 16-bit 44.1 kHz stereo is split with shntool. Every other layout uses `flac` sample offsets. The native Go engine stays unimplemented ([#10](https://github.com/marcatos/cuearr/issues/10)).

## Accepted

| Case | Behavior |
|---|---|
| One `FILE`, FLAC image, one `.cue` | Split, verify, publish |
| One `FILE`, WAV, APE, or WavPack image, one `.cue` | 16-bit 44.1 kHz stereo is split by shntool. Every other sample rate or bit depth is split with `flac --skip/--until` using sample offsets: one CUE frame is 1/75 second. Extensible PCM is read directly. More than two channels must be WAVE_FORMAT_EXTENSIBLE. APE and WavPack are decoded to FLAC with ffmpeg first |
| UTF-8 titles, performers, and album names, including a UTF-8 BOM | Kept in tags and filenames. `/ \ : * ? " < > \|` and control characters become spaces. A sheet that is not UTF-8 is read as Shift-JIS when the bytes are Shift-JIS pairs, and as Windows-1252 otherwise |
| One track in a `FILE`, with only `INDEX 01 00:00:00` | The whole image is encoded to one FLAC. shntool is not asked to cut it |
| `INDEX 00` before the first `INDEX 01` (pregap / HTOA) | Dropped by default: track length starts at `INDEX 01`. Settings **Keep pregap audio as track 0** publishes it as track 0 titled Pregap |
| `REM DATE` with a four-digit year | Album folder is `Artist - Album (Year)` |
| No `REM DATE` | Album folder is `Artist - Album` |
| Album `PERFORMER` set | That name is the artist folder component |
| Album `PERFORMER` empty, every named track shares one performer | That performer is used |
| Album `PERFORMER` empty, track performers differ | Artist component is `Various Artists` |
| `REM DISCNUMBER` on a single image | One album folder. Track files are `D-NN - Title.flac` |
| Several `FILE` lines, each a basename in the album folder | Each image is split. Tracks land in the same `Artist - Album (Year)` folder. Disc numbers come from `REM DISCNUMBER`, or from the file order when that tag is absent |
| A `FILE` basename that contains `..` but no separator (`Live... at X.flac`) | Accepted. The name is one path segment |
| Windows reserved names (`CON`, `AUX`, `COM1`, …) | A trailing `_` is added so the file can be created |

The published directory is one leaf, `Artist - Album` or `Artist - Album (Year)`, because Lidarr's download scanner reads the leaf that way.

## Rejected

| Case | Result |
|---|---|
| A `FILE` name that is a path (`disc1/album.flac`, `../other.flac`, or a name that is only `..`) | Rejected. The audio file must sit next to the CUE sheet. Dots inside a basename are kept |
| A named `FILE` that is not in the album folder | Rejected before the job is queued |
| A second `.cue` beside the image | Rejected at detection |
| WAV, APE, or WavPack that ffmpeg cannot decode | The job fails. The Docker image and the LXC script install ffmpeg |
| No album title, or no artist on the album and no track performer | No `Artist - Album` folder; the job keeps the collision-safe fallback name |
| Native engine selected | HTTP 400, not implemented |

Names longer than 80 characters are truncated.
