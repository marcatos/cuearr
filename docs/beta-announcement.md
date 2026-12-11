# Beta announcement (draft)

The owner posts this. It is not published from this file.

---

Cuearr v0.7.0 is ready for a small beta.

Cuearr watches a folder of lossless albums that are still one image plus a CUE sheet, splits them into per-track FLAC, and can ask Lidarr to import the result. Plex then sees those tracks only if they land in a music folder Plex already scans. Cuearr does not replace Lidarr or Plex.

What you can try:

- Docker, from the 10-minute onboarding: https://github.com/marcatos/cuearr/blob/v0.7.0/docs/onboarding.md
- Image: `ghcr.io/marcatos/cuearr:v0.7.0` (`:latest` is the same release)
- A CUE sheet may name more than one audio file. Each file has to sit next to the `.cue`. The tracks are published in one `Artist - Album (Year)` folder.
- After a verified split, Settings can request a Lidarr download scan. The job page shows whether that import is waiting, imported, failed, or skipped, and a failed import can be requested again.
- Notes and limits: https://github.com/marcatos/cuearr/blob/v0.7.0/CHANGELOG.md and https://github.com/marcatos/cuearr/blob/v0.7.0/docs/corpus-policies.md
- If something fails: https://github.com/marcatos/cuearr/blob/v0.7.0/docs/troubleshooting.md

Please use an album you are allowed to process. Do not attach the audio to a GitHub issue. A CUE sheet and the job log are enough.

Not in this beta: the native Go splitter, and an Unraid install that we have not run ourselves. The Unraid template is in the repo if you want to try it and tell us what happened.

Signup: open a Beta tester issue from https://github.com/marcatos/cuearr/issues/new/choose
