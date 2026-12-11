# Corpus policies

These are the albums Cuearr v0.8.1 accepts or rejects. The splitter is shntool. The native Go engine stays unimplemented ([#10](https://github.com/marcatos/cuearr/issues/10)).

## Accepted

| Case | Behavior |
|---|---|
| One `FILE`, FLAC image, one `.cue` | Split, verify, publish |
| One `FILE`, PCM WAV image, one `.cue` | Split to FLAC, then the same verify and publish path |
| UTF-8 titles, performers, and album names, including a UTF-8 BOM | Kept in tags and filenames. `/ \ : * ? " < > \|` and control characters become spaces. A sheet that is not UTF-8 is read as Shift-JIS when the bytes are Shift-JIS pairs, and as Windows-1252 otherwise |
| One track in a `FILE`, with only `INDEX 01 00:00:00` | The whole image is encoded to one FLAC. shntool is not asked to cut it |
| `INDEX 00` before the first `INDEX 01` (pregap / HTOA) | Not published as its own track. Track length starts at `INDEX 01` |
| `REM DATE` with a four-digit year | Album folder is `Artist - Album (Year)` |
| No `REM DATE` | Album folder is `Artist - Album` |
| Album `PERFORMER` set | That name is the artist folder component |
| Album `PERFORMER` empty, every named track shares one performer | That performer is used |
| Album `PERFORMER` empty, track performers differ | Artist component is `Various Artists` |
| `REM DISCNUMBER` on a single image | One album folder. Track files are `D-NN - Title.flac` |
| Several `FILE` lines, each a basename in the album folder | Each image is split. Tracks land in the same `Artist - Album (Year)` folder. Disc numbers come from `REM DISCNUMBER`, or from the file order when that tag is absent |
| Windows reserved names (`CON`, `AUX`, `COM1`, …) | A trailing `_` is added so the file can be created |

The published directory is one leaf, `Artist - Album` or `Artist - Album (Year)`, because Lidarr's download scanner reads the leaf that way.

## Rejected

| Case | Result |
|---|---|
| A `FILE` name that is a path (`disc1/album.flac` or `../other.flac`) | Rejected. The audio file must sit next to the CUE sheet |
| A named `FILE` that is not in the album folder | Rejected before the job is queued |
| A second `.cue` beside the image | Rejected at detection |
| APE, WavPack, and other non-FLAC/PCM-WAV images | Rejected with `unsupported image` before a split is attempted |
| Non-PCM WAV | Unsupported |
| No album title, or no artist on the album and no track performer | No `Artist - Album` folder; the job keeps the collision-safe fallback name |
| Native engine selected | HTTP 400, not implemented |

Names longer than 80 characters are truncated.
