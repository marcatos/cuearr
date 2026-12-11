package ffmpeg

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

// Client decodes lossless images to FLAC with ffmpeg.
type Client struct {
	runner  ports.CommandRunner
	binPath string
}

func New(runner ports.CommandRunner, binPath string) *Client {
	if binPath == "" {
		binPath = "ffmpeg"
	}
	return &Client{runner: runner, binPath: binPath}
}

func (c *Client) ToFLAC(ctx context.Context, sourcePath, destPath string) error {
	start := time.Now()
	slog.Default().Info("ffmpeg transcode started", "source", filepath.Base(sourcePath))
	_, stderr, exitCode, err := c.runner.Run(ctx, c.binPath,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", sourcePath,
		"-c:a", "flac",
		destPath,
	)
	if err != nil {
		slog.Default().Error("ffmpeg transcode failed", "source", filepath.Base(sourcePath), "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return fmt.Errorf("ffmpeg decode %s: %w", filepath.Base(sourcePath), err)
	}
	if exitCode != 0 {
		err = fmt.Errorf("ffmpeg decode %s: exit %d: %s", filepath.Base(sourcePath), exitCode, strings.TrimSpace(stderr))
		slog.Default().Error("ffmpeg transcode failed", "source", filepath.Base(sourcePath), "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	slog.Default().Info("ffmpeg transcode finished", "source", filepath.Base(sourcePath), "duration_ms", time.Since(start).Milliseconds())
	return nil
}
