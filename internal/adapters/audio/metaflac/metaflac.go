package metaflac

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

// tagFields are removed before tagging so a copied source FLAC never keeps a
// stale value. TOTALTRACKS is only removed: TRACKTOTAL is the Vorbis name.
// DISCTOTAL and TOTALDISCS are both written because readers differ (TagLib,
// Lidarr, Plex, Jellyfin and Navidrome read either).
var tagFields = []string{"TITLE", "ARTIST", "ALBUMARTIST", "ALBUM", "TRACKNUMBER", "DATE",
	"TRACKTOTAL", "TOTALTRACKS", "DISCNUMBER", "DISCTOTAL", "TOTALDISCS"}

type Client struct {
	runner      ports.CommandRunner
	binPath     string
	flacBinPath string
}

func New(runner ports.CommandRunner, binPath string) *Client {
	flacBinPath := filepath.Join(filepath.Dir(binPath), "flac"+filepath.Ext(binPath))
	return &Client{runner: runner, binPath: binPath, flacBinPath: flacBinPath}
}

func (c *Client) Layout(ctx context.Context, path string) (ports.FLACInfo, error) {
	rate, err := c.showInt(ctx, path, "--show-sample-rate")
	if err != nil {
		return ports.FLACInfo{}, err
	}
	bits, err := c.showInt(ctx, path, "--show-bps")
	if err != nil {
		return ports.FLACInfo{}, err
	}
	channels, err := c.showInt(ctx, path, "--show-channels")
	if err != nil {
		return ports.FLACInfo{}, err
	}
	samples, err := c.showInt(ctx, path, "--show-total-samples")
	if err != nil {
		return ports.FLACInfo{}, err
	}
	if rate <= 0 {
		return ports.FLACInfo{}, fmt.Errorf("metaflac sample rate: invalid rate %d", rate)
	}
	return ports.FLACInfo{
		SampleRate:    int(rate),
		BitsPerSample: int(bits),
		Channels:      int(channels),
		TotalSamples:  samples,
		Duration:      time.Duration(samples) * time.Second / time.Duration(rate),
	}, nil
}

func (c *Client) showInt(ctx context.Context, path, flag string) (int64, error) {
	stdout, stderr, code, err := c.runner.Run(ctx, c.binPath, flag, path)
	if err != nil {
		return 0, fmt.Errorf("metaflac %s: %w", flag, err)
	}
	if code != 0 {
		return 0, fmt.Errorf("metaflac %s: exit %d: %s", flag, code, strings.TrimSpace(stderr))
	}
	value, err := strconv.ParseInt(strings.TrimSpace(stdout), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("metaflac %s: parse %q: %w", flag, strings.TrimSpace(stdout), err)
	}
	return value, nil
}

func (c *Client) Inspect(ctx context.Context, path string) (ports.FLACInfo, error) {
	rateOut, rateErr, rateCode, err := c.runner.Run(ctx, c.binPath, "--show-sample-rate", path)
	if err != nil {
		return ports.FLACInfo{}, fmt.Errorf("metaflac sample rate: %w", err)
	}
	if rateCode != 0 {
		return ports.FLACInfo{}, fmt.Errorf("metaflac sample rate: exit %d: %s", rateCode, strings.TrimSpace(rateErr))
	}
	sampleRate, err := strconv.Atoi(strings.TrimSpace(rateOut))
	if err != nil {
		return ports.FLACInfo{}, fmt.Errorf("metaflac sample rate: parse %q: %w", strings.TrimSpace(rateOut), err)
	}
	if sampleRate <= 0 {
		return ports.FLACInfo{}, fmt.Errorf("metaflac sample rate: invalid rate %d", sampleRate)
	}

	samplesOut, samplesErr, samplesCode, err := c.runner.Run(ctx, c.binPath, "--show-total-samples", path)
	if err != nil {
		return ports.FLACInfo{}, fmt.Errorf("metaflac total samples: %w", err)
	}
	if samplesCode != 0 {
		return ports.FLACInfo{}, fmt.Errorf("metaflac total samples: exit %d: %s", samplesCode, strings.TrimSpace(samplesErr))
	}
	totalSamples, err := strconv.ParseInt(strings.TrimSpace(samplesOut), 10, 64)
	if err != nil {
		return ports.FLACInfo{}, fmt.Errorf("metaflac total samples: parse %q: %w", strings.TrimSpace(samplesOut), err)
	}

	_, decodeErr, decodeCode, err := c.runner.Run(ctx, c.flacBinPath, "-t", "--silent", path)
	if err != nil {
		return ports.FLACInfo{}, fmt.Errorf("flac decode test: %w", err)
	}
	if decodeCode != 0 {
		return ports.FLACInfo{}, fmt.Errorf("flac decode test: exit %d: %s", decodeCode, strings.TrimSpace(decodeErr))
	}

	duration := time.Duration(totalSamples) * time.Second / time.Duration(sampleRate)
	return ports.FLACInfo{
		SampleRate:   sampleRate,
		TotalSamples: totalSamples,
		Duration:     duration,
	}, nil
}

func tagArgs(tags ports.TrackTags) []string {
	pairs := [][2]string{
		{"TITLE", tags.Title},
		{"ARTIST", tags.Artist},
		{"ALBUMARTIST", tags.AlbumArtist},
		{"ALBUM", tags.Album},
		{"TRACKNUMBER", tags.TrackNumber},
		{"DATE", tags.Date},
		{"TRACKTOTAL", tags.TrackTotal},
		{"DISCNUMBER", tags.DiscNumber},
		{"DISCTOTAL", tags.DiscTotal},
		{"TOTALDISCS", tags.DiscTotal},
	}
	args := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		if pair[1] == "" {
			continue
		}
		args = append(args, "--set-tag="+pair[0]+"="+pair[1])
	}
	return args
}

func (c *Client) EncodeFLAC(ctx context.Context, sourcePath, destPath string) error {
	start := time.Now()
	slog.Default().Info("flac encode started", "source", filepath.Base(sourcePath))
	var err error
	if strings.EqualFold(filepath.Ext(sourcePath), ".flac") {
		err = copyFile(sourcePath, destPath)
	} else {
		_, stderr, exitCode, runErr := c.runner.Run(ctx, c.flacBinPath, "-s", "-f", "-o", destPath, sourcePath)
		if runErr != nil {
			err = fmt.Errorf("flac encode %q: %w", sourcePath, runErr)
		} else if exitCode != 0 {
			err = fmt.Errorf("flac encode %q: exit %d: %s", sourcePath, exitCode, strings.TrimSpace(stderr))
		}
	}
	if err != nil {
		slog.Default().Error("flac encode failed", "source", filepath.Base(sourcePath), "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	slog.Default().Info("flac encode finished", "source", filepath.Base(sourcePath), "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func copyFile(sourcePath, destPath string) error {
	in, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("open flac source %q: %w", sourcePath, err)
	}
	defer in.Close()
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("create flac %q: %w", destPath, err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy flac %q: %w", sourcePath, err)
	}
	return out.Sync()
}

func (c *Client) ApplyTags(ctx context.Context, path string, tags ports.TrackTags) error {
	args := make([]string, 0, len(tagFields)*2+5)
	for _, field := range tagFields {
		args = append(args, "--remove-tag="+field)
	}
	args = append(args, tagArgs(tags)...)
	args = append(args, path)
	_, stderr, exitCode, err := c.runner.Run(ctx, c.binPath, args...)
	if err != nil {
		return fmt.Errorf("metaflac apply tags: %w", err)
	}
	if exitCode != 0 {
		return fmt.Errorf("metaflac apply tags: exit %d: %s", exitCode, strings.TrimSpace(stderr))
	}
	return nil
}
