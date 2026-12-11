# Troubleshooting

Start with the job page. **Split status** and **Import status** are separate. A failed import does not undo a verified split.

## Login

The form asks for a password only. There is no username. The password is the one set in `CUEARR_INITIAL_PASSWORD` on the first start, or a password saved later in Settings. Changing the environment variable after the first start does not replace a password already stored in SQLite.

## The queue never grows

- The watch folder must contain one album directory with one `.cue` and the audio files that `.cue` names.
- Two `.cue` files in one directory are rejected. Keep one sheet.
- A `FILE` name must be a file next to the `.cue`, not a path (`disc1/album.flac` or `../other.flac` is rejected). The job error names the missing file.
- The container user is uid 1000. A bind-mounted watch or output directory must be writable by that user.

## The job is failed

| Message | What to do |
|---|---|
| permission / read-only | Fix ownership on the source and on the output directory, then retry. |
| no space | Free space on the output volume, then retry. |
| multiple CUE | Leave one `.cue` in the album folder. |
| image file not found | Copy every audio file named in the CUE into that folder. |
| duration / track count | The image and the CUE are not the same album, or the indexes do not match the audio length. |
| single-track image | Cuearr encodes that image with `flac` instead of asking shntool to cut a single index at `00:00:00`. Install `flac` and retry if the encoder is missing. |
| ffmpeg is required / ffmpeg decode | The image is APE or WavPack. Install ffmpeg and retry. The Docker image already includes it. |
| unsupported WAV / not PCM | The WAV is not 8, 16, or 24-bit PCM. Extensible PCM is rewritten to a format-1 header automatically. Float and other bit depths are not. |
| duration does not match, and the image is not 16-bit 44.1 kHz | shntool in this image seeks as 16-bit 44.1 kHz CD audio. A 96 kHz or 24-bit image is cut short. Cuearr's duration check fails the job instead of publishing those tracks. |
| lidarr command timed out | Raise **Lidarr command timeout** in Settings. The default wait is 10 minutes. A second scan of that job waits for the same period. |
| shntool / exited | The image is missing `shntool`, `cuetools`, or `flac`, or shntool rejected the file. The log has the command. |

The job page repeats a short version of these hints. Retry is on the failed job; it keeps the attempt history.

## A long album blocks the queue

The worker runs one job at a time. A second album stays queued until the first split finishes, including an ffmpeg decode or a rewrite of a large WAV. The temporary file is written under the job staging directory and removed when the job ends, including when the duration check fails. A one-hour 24-bit WAV needs free space for a second copy of that WAV while the attempt runs. On 2026-12-11 a 1.0 GB image peaked at about 1.5 GB of staging and about 11 MiB of container memory, then the duration check failed the job. See [the regression note](regression-2026-12-11.md).

## Lidarr did not import

Import status `Not requested` means the split is done and Lidarr has not been asked. Enable **Request Lidarr import** in Settings, set the URL and API key, and add a path map when Cuearr and Lidarr see different paths (`/out=>/downloads/cuearr`).

`Import failed` or `Skipped` can be requested again. `Imported` cannot.

Lidarr's download scanner reads the leaf folder. It must be `Artist - Album` or `Artist - Album (Year)`. A folder that is only the album title is reported as an unknown artist. The artist must already exist in Lidarr for a matched import. Cuearr does not add artists.

`Waiting on Lidarr` means Cuearr posted `DownloadedAlbumsScan` and is reading the command until it finishes.

## Plex does not show the album

Cuearr never calls Plex. Follow [Plex after import](plex-after-import.md). The files have to land in a folder that library already scans.

## Backup

`cuearr backup` and `cuearr restore` are described in [SQLite backup](sqlite-backup.md). Stop Cuearr before a restore. Do not copy `cuearr.db` with `cp` while the process is running.
