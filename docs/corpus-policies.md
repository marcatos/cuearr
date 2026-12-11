# Corpus policies

These are the albums Cuearr v0.6 accepts or rejects. The splitter is shntool. The native Go engine stays unimplemented ([#10](https://github.com/marcatos/cuearr/issues/10)).

## Accepted

| Case | Behavior |
|---|---|
| One `FILE`, FLAC image, one `.cue` | Split, verify, publish |
| One `FILE`, PCM WAV image, one `.cue` | Split to FLAC, then the same verify and publish path |
| UTF-8 titles, performers, and album names | Kept in tags and filenames. `/ \ : * ? " < > \|` and control characters become spaces |
| `REM DATE` with a four-digit year | Album folder is `Artist - Album (Year)` |
| No `REM DATE` | Album folder is `Artist - Album` |
| Album `PERFORMER` set | That name is the artist folder component |
| Album `PERFORMER` empty, every named track shares one performer | That performer is used |
| Album `PERFORMER` empty, track performers differ | Artist component is `Various Artists` |
| `REM DISCNUMBER` on a single image | One album folder. Track files are `D-NN - Title.flac` |
| `INDEX 00` (pregap) | Stored only. Track length starts at `INDEX 01` |
| Windows reserved names (`CON`, `AUX`, `COM1`, …) | A trailing `_` is added so the file can be created |

The published directory is one leaf, `Artist - Album` or `Artist - Album (Year)`, because Lidarr's download scanner reads the leaf that way.

## Rejected

| Case | Result |
|---|---|
| A second `FILE` in the same CUE | `ErrMultiFileCue`. Separate disc images are not split |
| A second `.cue` beside the image | Rejected at detection |
| APE or other non-FLAC/PCM-WAV images | Unsupported |
| Non-PCM WAV | Unsupported |
| No album title, or no artist on the album and no track performer | No `Artist - Album` folder; the job keeps the collision-safe fallback name |
| Native engine selected | HTTP 400, not implemented |

Cuearr does not convert character encodings. A CUE sheet that is not UTF-8 can produce mojibake in tags and names; re-save it as UTF-8 before dropping it in the watch folder.
