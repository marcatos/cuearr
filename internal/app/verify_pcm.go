package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// ErrPCMMismatch means the decoded samples of the split tracks, joined in
// order, are not byte-identical to the covered range of the source image.
var ErrPCMMismatch = errors.New("split output PCM does not match source image")

// PCMMismatchCounter counts bit-exact verification failures since start.
type PCMMismatchCounter struct{ n atomic.Int64 }

func (c *PCMMismatchCounter) Inc() {
	if c != nil {
		c.n.Add(1)
	}
}

func (c *PCMMismatchCounter) Load() int64 {
	if c == nil {
		return 0
	}
	return c.n.Load()
}

// pcmSourcePath picks the file whose samples are the reference. The user's
// WAV or FLAC is preferred over a staged rewrite so the rewrite is proven
// too; APE and WavPack are compared through their staged FLAC decode.
func pcmSourcePath(original, prepared string) string {
	switch strings.ToLower(filepath.Ext(original)) {
	case ".wav", ".flac":
		return original
	}
	return prepared
}

// verifyPCM proves the outputs are the source samples [startSample, endSample)
// in order, byte for byte. A nil PCM reader turns the check off.
func (r JobRunner) verifyPCM(
	ctx context.Context,
	sourcePath string,
	outputs []string,
	info ports.FLACInfo,
	startSample, endSample int64,
) (digest string, err error) {
	if r.PCM == nil {
		return "", nil
	}
	if info.Channels <= 0 || info.BitsPerSample <= 0 {
		return "", fmt.Errorf("bit-exact verification: unknown PCM layout for %q", filepath.Base(sourcePath))
	}
	if startSample < 0 || endSample < startSample {
		return "", fmt.Errorf("bit-exact verification: invalid sample range %d:%d", startSample, endSample)
	}
	start := time.Now()
	log := r.logger()
	frame := int64(info.Channels * ((info.BitsPerSample + 7) / 8))
	defer func() {
		attrs := []any{"source", filepath.Base(sourcePath), "tracks", len(outputs),
			"start_sample", startSample, "end_sample", endSample,
			"duration_ms", time.Since(start).Milliseconds(), "ok", err == nil}
		if err != nil {
			if errors.Is(err, ErrPCMMismatch) {
				r.PCMMismatches.Inc()
			}
			log.Error("bit-exact PCM verification failed", append(attrs, "error", err.Error())...)
			return
		}
		log.Info("bit-exact PCM verification passed", attrs...)
	}()

	want, wantBytes, err := r.hashSourceRange(ctx, sourcePath, startSample*frame, (endSample-startSample)*frame)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var gotBytes int64
	for i, path := range outputs {
		n, hashErr := r.hashWhole(ctx, path, h)
		if hashErr != nil {
			return "", fmt.Errorf("bit-exact verification: decode output %d %q: %w", i+1, filepath.Base(path), hashErr)
		}
		gotBytes += n
	}
	got := hex.EncodeToString(h.Sum(nil))
	if gotBytes != wantBytes || got != want {
		return "", fmt.Errorf("%w: outputs %d bytes sha256 %s, source samples %d:%d %d bytes sha256 %s",
			ErrPCMMismatch, gotBytes, short(got), startSample, endSample, wantBytes, short(want))
	}
	return got, nil
}

// pcmLogLine is appended to the job log after a passing bit-exact check.
func pcmLogLine(source, digest string) string {
	if digest == "" {
		return ""
	}
	return fmt.Sprintf("pcm_verified=true source=%s sha256=%s", filepath.Base(source), digest)
}

func short(sum string) string {
	if len(sum) > 16 {
		return sum[:16]
	}
	return sum
}

func (r JobRunner) hashSourceRange(ctx context.Context, path string, skip, length int64) (string, int64, error) {
	rc, err := r.PCM.OpenPCM(ctx, path)
	if err != nil {
		return "", 0, fmt.Errorf("bit-exact verification: open source %q: %w", filepath.Base(path), err)
	}
	if _, err := io.CopyN(io.Discard, rc, skip); err != nil {
		_ = rc.Close()
		return "", 0, fmt.Errorf("%w: source %q ends inside the dropped pregap: %v", ErrPCMMismatch, filepath.Base(path), err)
	}
	h := sha256.New()
	n, err := io.CopyN(h, rc, length)
	if err != nil && !errors.Is(err, io.EOF) {
		_ = rc.Close()
		return "", 0, fmt.Errorf("bit-exact verification: read source %q: %w", filepath.Base(path), err)
	}
	if errors.Is(err, io.EOF) {
		// Short source: Close reports a decoder failure; otherwise the
		// byte count difference is reported as a mismatch.
		if closeErr := rc.Close(); closeErr != nil {
			return "", 0, fmt.Errorf("bit-exact verification: decode source %q: %w", filepath.Base(path), closeErr)
		}
	} else {
		_ = rc.Close()
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func (r JobRunner) hashWhole(ctx context.Context, path string, w io.Writer) (int64, error) {
	rc, err := r.PCM.OpenPCM(ctx, path)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(w, rc)
	closeErr := rc.Close()
	if err != nil {
		return n, err
	}
	return n, closeErr
}

// verifySplitPCM derives the covered sample range from the CUE group: the
// outputs start at track 1 INDEX 01 (a dropped HTOA pregap is skipped; keep
// adds a track 0 at 00:00:00) and the last track runs to the end of the image.
func (r JobRunner) verifySplitPCM(ctx context.Context, original, source, cuePath string, group domain.CueSheet, outputs []string, info ports.FLACInfo) (string, error) {
	if r.PCM == nil {
		return "", nil
	}
	sheet := group
	if len(sheet.Tracks) == 0 {
		loaded, err := r.cueSheet(cuePath)
		if err != nil {
			return "", err
		}
		sheet = loaded
	}
	if info.Channels <= 0 || info.BitsPerSample <= 0 || info.TotalSamples <= 0 {
		layout, err := r.sourceLayout(ctx, source)
		if err != nil {
			return "", fmt.Errorf("bit-exact verification: source layout: %w", err)
		}
		info = layout
	}
	spans, err := domain.TrackSampleSpans(sheet, info.SampleRate, info.TotalSamples)
	if err != nil {
		return "", fmt.Errorf("bit-exact verification: %w", err)
	}
	return r.verifyPCM(ctx, pcmSourcePath(original, source), outputs, info, spans[0].Start, spans[len(spans)-1].End)
}
