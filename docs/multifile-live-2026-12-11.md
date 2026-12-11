# Multi-file split on CT184 (2026-12-11)

Image `ghcr.io/marcatos/cuearr:v0.7.0`. The album lived only under `/data/downloads/cuearr-test/multifile-live`, which is not the directory the long-running Cuearr watches. Lidarr import stayed off for this container. The main Cuearr container was not reconfigured and its password was not changed.

Each image was six seconds of PCM WAV, with two tracks at `00:00:00` and `00:03:00`. A CUE that names a single track at `00:00:00` only is not a shntool split: shntool discards that zero point and reports `no split points given`.

The one-off container wrote:

- `Cuearr Test - Two File Album/1-01 - Disc One A.flac`
- `Cuearr Test - Two File Album/1-02 - Disc One B.flac`
- `Cuearr Test - Two File Album/2-01 - Disc Two A.flac`
- `Cuearr Test - Two File Album/2-02 - Disc Two B.flac`

The job log recorded `status=completed`, four output files, and `split_duration_ms=1175`. The container and the album directory were removed after that check.
