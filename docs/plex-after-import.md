# Plex after a Lidarr import

Cuearr does not talk to Plex. Plex sees tracks only after they are files in a folder a Plex music library already scans.

## Expected flow

1. Cuearr finishes a job as `completed` and, when import is enabled, `imported`.
2. The published folder is one leaf Lidarr can parse: `Artist - Album` or `Artist - Album (Year)`. Track files are `NN - Title.flac`, or `D-NN - Title.flac` when the album has more than one disc.
3. Lidarr's completed download scan copies or moves those tracks into the music root configured for that artist.
4. Plex's music library, pointed at that same root, picks them up on its next scan (or when you choose **Scan Library Files** on that library).
5. The album shows under the artist. Each track plays as a normal FLAC. Tags Cuearr writes are `TITLE`, `ARTIST`, `ALBUMARTIST`, `ALBUM`, `TRACKNUMBER`, and `DATE` when the CUE sheet has a date.

If the leaf folder is only the album title, Lidarr records an unknown artist and Plex never sees a matched album. Fix the folder name, then request the Lidarr import again.

## Live check on 2026-12-11

Not run.

The Plex server that shares this homelab's music root has two music libraries, `Music` and `OldMusic`. Both are the live library. There is no separate test library, and a scan would update the live one. Plex settings were not changed.

To try it yourself, add one disposable artist in Lidarr with search turned off, let Cuearr import that album only, scan the Plex music library, confirm the album plays, then delete the artist in Lidarr with files and empty the Plex trash. Do not point Cuearr at the rest of the library.
