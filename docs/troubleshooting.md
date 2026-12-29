# Troubleshooting

Start with the job page. **Split status** and **Import status** are separate. A failed import does not undo a verified split. The saved options are listed in [settings](settings.md).

## Login

The form asks for a password only. There is no username. The password is the one set in `CUEARR_INITIAL_PASSWORD` on the first start, or a password saved later in Settings. Changing the environment variable after the first start does not replace a password already stored in SQLite.

## The queue never grows

- The watch folder must contain one album directory with one `.cue` and the audio files that `.cue` names.
- Two `.cue` files in one directory are rejected. Keep one sheet.
- A `FILE` name must be a file next to the `.cue`, not a path (`disc1/album.flac` or `../other.flac` is rejected). The job error names the missing file.
- The container user is uid 1000. A bind-mounted watch or output directory must be writable by that user.

## A FLAC with an embedded CUE sheet is not picked up

Cuearr reads an embedded sheet only when the folder has **no** `.cue` file and exactly **one** lossless image, a `.flac` or a `.wv`. For WavPack, check the APEv2 tag with `wvtag -l album.wv` / `wvunpack -c album.wv` (the item must be called `Cuesheet`, any case). Check with `metaflac --export-cuesheet-to=- album.flac` (block) or `metaflac --show-tag=CUESHEET album.flac` (tag). Fewer than two audio tracks means it is a normal single-track file and is skipped on purpose. A sidecar `.cue` always wins; delete it if it is wrong and the embedded one is right.

## The job is failed

| Message | What to do |
|---|---|
| permission / read-only | Fix ownership on the source and on the output directory, then retry. |
| no space | Free space on the output volume, then retry. |
| multiple CUE | Enable Prefer FLAC CUE for matching FLAC/WAV alternatives, or leave one `.cue` in the album folder. |
| image file not found | Copy every audio file named in the CUE into that folder. |
| duration / track count | The image and the CUE are not the same album, or the indexes do not match the audio length. |
| single-track image | Cuearr encodes that image with `flac` instead of asking shntool to cut a single index at `00:00:00`. Install `flac` and retry if the encoder is missing. |
| ffmpeg is required / ffmpeg decode | The image is APE or WavPack. Install ffmpeg and retry. The Docker image already includes it. |
| unsupported WAV / not PCM | The WAV is not 8, 16, or 24-bit PCM. Extensible PCM is rewritten to a format-1 header automatically. Float and other bit depths are not. |
| duration does not match | The image length and the CUE indexes disagree. 16-bit 44.1 kHz stereo is cut by shntool. Other rates and bit depths are cut by `flac` at exact sample offsets. |
| lidarr command timed out | Raise **Lidarr command timeout** in Settings. The default wait is 10 minutes. A second scan of that job waits for the same period. |
| album folder already holds another disc | Discs in sibling folders (`CD1/`, `CD2/`) are normally grouped into one album folder. This error means the disc already published there belongs to a different box set: the two sheets disagree on the number of discs (`REM TOTALDISCS`, `REM DISCNUMBER 2/3` or a `CD 2 of 3` folder), or a disc number is beyond the other's total. Fix the sheet or folder name, or move every disc into one folder with one CUE sheet (`REM DISCNUMBER` per `FILE`), then retry. `cuearr check --out <root>` shows which discs a folder would join. See [corpus policies](corpus-policies.md). |
| data track | The CUE lists a `MODE1/2352` or other non-audio track (enhanced CD). Remove that `TRACK` block from the sheet, then retry. |
| NUL bytes | The CUE is UTF-16 without a byte order mark. Save it as UTF-8 or as UTF-16 with BOM. |
| shntool / exited | The image is missing `shntool`, `cuetools`, or `flac`, or shntool rejected the file. The log has the command. |

The job page repeats a short version of these hints. Retry is on the failed job; it keeps the attempt history.

## A long album blocks the queue

The worker runs one job at a time, so a long split still occupies it until that attempt finishes. A failed attempt then waits **Retry backoff** seconds (default 15) and is claimed only after other jobs that are already eligible. A one-hour 24-bit 96 kHz image split with `flac` used about 870 MB of staging for the two output tracks and about 11 MiB of container memory. See [the regression note](regression-2026-12-11.md).

## Lidarr did not import

Import status `Not requested` means the split is done and Lidarr has not been asked. Enable **Request Lidarr import** in Settings, set the URL and API key, and add a path map when Cuearr and Lidarr see different paths (`/out=>/downloads/cuearr`).

`Import failed` or `Skipped` can be requested again. `Imported` cannot.

Lidarr's download scanner reads the leaf folder. It must be `Artist - Album` or `Artist - Album (Year)`. A folder that is only the album title is reported as an unknown artist. The artist must already exist in Lidarr for a matched import. Cuearr does not add artists.

`Waiting on Lidarr` means Cuearr posted `DownloadedAlbumsScan` and is reading the command until it finishes.

## Plex does not show the album

Cuearr never calls Plex. Follow [Plex after import](plex-after-import.md). The files have to land in a folder that library already scans.

## Backup

`cuearr backup` and `cuearr restore` are described in [SQLite backup](sqlite-backup.md). Stop Cuearr before a restore. Do not copy `cuearr.db` with `cp` while the process is running.
