package flacsplit

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// Splitter cuts FLAC or WAV with flac --skip/--until sample numbers.
type Splitter struct {
	runner  ports.CommandRunner
	binPath string
	log     *slog.Logger
}

func New(runner ports.CommandRunner, binPath string) *Splitter {
	if binPath == "" {
		binPath = "flac"
	}
	return &Splitter{runner: runner, binPath: binPath, log: slog.Default()}
}

func (s *Splitter) SplitSamples(ctx context.Context, sourcePath string, spans []domain.SampleSpan, outDir string) (result ports.SplitResult, err error) {
	start := time.Now()
	s.log.Info("sample split started", "source", filepath.Base(sourcePath), "tracks", len(spans))
	defer func() {
		attrs := []any{
			"source", filepath.Base(sourcePath),
			"tracks", len(spans),
			"duration_ms", time.Since(start).Milliseconds(),
			"ok", err == nil,
		}
		if err != nil {
			attrs = append(attrs, "error", err.Error())
			s.log.Error("sample split failed", attrs...)
			return
		}
		s.log.Info("sample split finished", attrs...)
	}()
	if err = ctx.Err(); err != nil {
		return ports.SplitResult{}, err
	}
	if err = os.MkdirAll(outDir, 0o755); err != nil {
		return ports.SplitResult{}, err
	}
	files := make([]string, 0, len(spans))
	var logLines []string
	for i, span := range spans {
		if span.End < span.Start {
			return ports.SplitResult{}, fmt.Errorf("track %d sample range %d:%d", i+1, span.Start, span.End)
		}
		dest := filepath.Join(outDir, fmt.Sprintf("%02d.flac", i+1))
		args := []string{
			"-s", "-f",
			"--skip=" + strconv.FormatInt(span.Start, 10),
			"--until=" + strconv.FormatInt(span.End, 10),
			"-o", dest,
			sourcePath,
		}
		trackStart := time.Now()
		_, stderr, exitCode, runErr := s.runner.Run(ctx, s.binPath, args...)
		if runErr != nil {
			return ports.SplitResult{Log: strings.Join(logLines, "\n"), OutputFiles: files}, fmt.Errorf("flac split track %d: %w", i+1, runErr)
		}
		if exitCode != 0 {
			return ports.SplitResult{Log: strings.Join(logLines, "\n"), OutputFiles: files},
				fmt.Errorf("flac split track %d: exit %d: %s", i+1, exitCode, strings.TrimSpace(stderr))
		}
		logLines = append(logLines, fmt.Sprintf("track %d samples %d:%d in %dms", i+1, span.Start, span.End, time.Since(trackStart).Milliseconds()))
		s.log.Info("sample split track written", "track", i+1, "start", span.Start, "end", span.End, "duration_ms", time.Since(trackStart).Milliseconds())
		files = append(files, dest)
	}
	return ports.SplitResult{OutputFiles: files, Log: strings.Join(logLines, "\n"), Duration: time.Since(start)}, nil
}
