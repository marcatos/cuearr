package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func (r JobRunner) splitJob(ctx context.Context, job domain.Job, staging string) (ports.SplitResult, error) {
	sheet, err := r.cueSheet(job.CuePath)
	if err != nil {
		return r.splitSingle(ctx, job, staging, domain.CueSheet{})
	}
	sheet = sheet.WithPregap(r.pregapMode())
	groups := sheet.FileGroups()
	if len(groups) == 1 && (len(groups[0].Tracks) >= 2 || r.Encoder == nil) && !domain.NeedsTranscode(job.ImagePath) {
		return r.splitSingle(ctx, job, staging, groups[0])
	}
	return r.splitFileGroups(ctx, job, staging, sheet)
}

func (r JobRunner) pregapMode() string {
	if r.Settings == nil {
		return domain.PregapDrop
	}
	return r.Settings().PregapMode()
}

func (r JobRunner) splitSingle(ctx context.Context, job domain.Job, staging string, group domain.CueSheet) (ports.SplitResult, error) {
	cuePath := job.CuePath
	if group.File != "" && len(group.Tracks) != 0 {
		rewritten := filepath.Join(staging, "split.cue")
		if err := os.WriteFile(rewritten, domain.FormatCue(group), 0o644); err != nil {
			return ports.SplitResult{}, err
		}
		cuePath = rewritten
	}
	return r.cutImage(ctx, job.ImagePath, cuePath, group, staging, filepath.Dir(job.ImagePath))
}

func (r JobRunner) splitFileGroups(ctx context.Context, job domain.Job, staging string, sheet domain.CueSheet) (ports.SplitResult, error) {
	groups := sheet.FileGroups()
	// Images sit beside the original sheet, which is also the folder of
	// ImagePath. CuePath may point into staging for an embedded sheet.
	dir := filepath.Dir(job.ImagePath)
	combined := ports.SplitResult{}
	files := make([]string, 0)
	for i, group := range groups {
		if err := domain.SafeImageName(group.File); err != nil {
			return combined, err
		}
		imageName := group.File
		cuePath := filepath.Join(staging, fmt.Sprintf("file-%d.cue", i+1))
		if err := os.WriteFile(cuePath, domain.FormatCue(group), 0o644); err != nil {
			return combined, fmt.Errorf("write split cue for %s: %w", imageName, err)
		}
		outDir := filepath.Join(staging, fmt.Sprintf("file-%d", i+1))
		var result ports.SplitResult
		var err error
		if len(group.Tracks) < 2 && r.Encoder != nil {
			imagePath, prepErr := r.prepareImage(ctx, filepath.Join(dir, imageName), staging)
			if prepErr != nil {
				return combined, prepErr
			}
			result, err = r.finishEncoded(ctx, filepath.Join(dir, imageName), imagePath, cuePath, group, outDir)
		} else {
			result, err = r.cutImage(ctx, filepath.Join(dir, imageName), cuePath, group, outDir, dir)
		}
		combined.Log = joinLogs(combined.Log, result.Log)
		combined.PCMVerified = append(combined.PCMVerified, result.PCMVerified...)
		combined.Duration += result.Duration
		if err != nil {
			return combined, fmt.Errorf("split %s: %w", imageName, err)
		}
		files = append(files, result.OutputFiles...)
	}
	combined.OutputFiles = files
	return combined, nil
}

func (r JobRunner) prepareImage(ctx context.Context, imagePath, staging string) (string, error) {
	if strings.EqualFold(filepath.Ext(imagePath), ".wav") {
		return r.prepareWAV(ctx, imagePath, staging)
	}
	if !domain.NeedsTranscode(imagePath) {
		return imagePath, nil
	}
	if r.Transcoder == nil {
		return "", fmt.Errorf("ffmpeg is required to decode %s", filepath.Base(imagePath))
	}
	dest := filepath.Join(staging, decodedName(imagePath, ".flac"))
	if err := r.Transcoder.ToFLAC(ctx, imagePath, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func (r JobRunner) prepareWAV(ctx context.Context, imagePath, staging string) (string, error) {
	probe, ok := r.WAVInspector.(ports.WAVShntoolProbe)
	if !ok {
		return imagePath, nil
	}
	ready, err := probe.ShntoolReady(ctx, imagePath)
	if err != nil {
		return "", fmt.Errorf("inspect WAV %s: %w", filepath.Base(imagePath), err)
	}
	if ready {
		return imagePath, nil
	}
	rewriter, ok := r.WAVInspector.(ports.WAVRewriter)
	if !ok {
		return "", fmt.Errorf("WAV %s needs a PCM rewrite before shntool", filepath.Base(imagePath))
	}
	dest := filepath.Join(staging, decodedName(imagePath, ".wav"))
	if err := rewriter.RewriteForShntool(ctx, imagePath, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func decodedName(imagePath, ext string) string {
	return "decoded-" + strings.TrimSuffix(filepath.Base(imagePath), filepath.Ext(imagePath)) + ext
}

func (r JobRunner) encodeWholeTrack(ctx context.Context, imagePath, outDir string) (ports.SplitResult, error) {
	if r.Encoder == nil {
		return ports.SplitResult{}, fmt.Errorf("single-track image %s cannot be split by shntool; flac encoder is not configured", filepath.Base(imagePath))
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ports.SplitResult{}, err
	}
	dest := filepath.Join(outDir, "encoded.flac")
	if err := r.Encoder.EncodeFLAC(ctx, imagePath, dest); err != nil {
		return ports.SplitResult{}, err
	}
	return ports.SplitResult{OutputFiles: []string{dest}, Log: "encoded whole image " + filepath.Base(imagePath)}, nil
}

func joinLogs(left, right string) string {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" {
		return right
	}
	if right == "" {
		return left
	}
	return left + "\n" + right
}
