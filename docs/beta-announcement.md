# Beta announcement (draft)

The owner posts this. It is not published from this file. The current image is v0.10.3.

---

Cuearr v0.10.3 is ready for a small beta.

Cuearr watches a folder of lossless albums that are still one image plus a CUE sheet, splits them into per-track FLAC, and can ask Lidarr to import the result. Plex then sees those tracks only if they land in a music folder Plex already scans. Cuearr does not replace Lidarr or Plex.

What you can try:

- Docker, from the 10-minute onboarding: https://github.com/marcatos/cuearr/blob/v0.10.3/docs/onboarding.md
- Image: `ghcr.io/marcatos/cuearr:v0.10.3` (`:latest` is the same release once that tag exists)
- 16-bit 44.1 kHz stereo is split with shntool. Other rates and bit depths, including 24-bit and 96 kHz, are split at exact CUE sample offsets. A CUE frame is 1/75 of a second.
- A CUE sheet may name more than one audio file. Each file has to sit next to the `.cue`. The tracks are published in one `Artist - Album (Year)` folder.
- Settings can keep the pregap as track 0. The default is to drop it. A failed split waits 15 seconds and lets other albums go first. The Lidarr command wait defaults to 10 minutes.
- After a verified split, Settings can request a Lidarr download scan. The job page shows whether that import is waiting, imported, failed, or skipped, and a failed import can be requested again.
- Notes and limits: https://github.com/marcatos/cuearr/blob/v0.10.3/CHANGELOG.md and https://github.com/marcatos/cuearr/blob/v0.10.3/docs/corpus-policies.md
- If something fails: https://github.com/marcatos/cuearr/blob/v0.10.3/docs/troubleshooting.md

Please use an album you are allowed to process. Do not attach the audio to a GitHub issue. A CUE sheet and the job log are enough.

Not in this beta: the native Go splitter. The Unraid template was installed and run on Unraid 7.4.0 Pro: the container started, the web UI answered, and a CUE album split and imported. It needs `--user 99:100`, which the template now sets. An isolated Plex, not the live music server, accepted a library refresh from Cuearr without a Plex.tv claim.

Signup: open a Beta tester issue from https://github.com/marcatos/cuearr/issues/new/choose
