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
		return r.splitSingle(ctx, job, staging)
	}
	groups := sheet.FileGroups()
	if len(groups) == 1 && (len(groups[0].Tracks) >= 2 || r.Encoder == nil) {
		return r.splitSingle(ctx, job, staging)
	}
	return r.splitFileGroups(ctx, job, staging, sheet)
}

func (r JobRunner) splitSingle(ctx context.Context, job domain.Job, staging string) (ports.SplitResult, error) {
	plan := domain.SplitPlan{
		CuePath:   job.CuePath,
		ImagePath: job.ImagePath,
		WorkDir:   filepath.Dir(job.ImagePath),
	}
	result, err := r.Splitter.Split(ctx, plan, staging)
	if err != nil {
		return result, err
	}
	imageInfo, err := r.inspectSource(ctx, job.ImagePath)
	if err != nil {
		return result, fmt.Errorf("inspect source image %q: %w", job.ImagePath, err)
	}
	if err := r.VerifySplit(ctx, job.CuePath, result.OutputFiles, imageInfo.Duration); err != nil {
		return result, err
	}
	sheet, err := r.cueSheet(job.CuePath)
	if err != nil {
		return result, err
	}
	renamed, err := RenameSplitTracks(result.OutputFiles, sheet)
	if err != nil {
		return result, err
	}
	result.OutputFiles = renamed
	return result, nil
}

func (r JobRunner) splitFileGroups(ctx context.Context, job domain.Job, staging string, sheet domain.CueSheet) (ports.SplitResult, error) {
	groups := sheet.FileGroups()
	dir := filepath.Dir(job.CuePath)
	combined := ports.SplitResult{}
	files := make([]string, 0)
	for i, group := range groups {
		if err := domain.SafeImageName(group.File); err != nil {
			return combined, err
		}
		imageName := group.File
		imagePath := filepath.Join(dir, imageName)
		if r.Preflight != nil {
			if err := r.Preflight.Check(ctx, imagePath, staging); err != nil {
				return combined, err
			}
		}
		cuePath := filepath.Join(staging, fmt.Sprintf("file-%d.cue", i+1))
		if err := os.WriteFile(cuePath, domain.FormatCue(group), 0o644); err != nil {
			return combined, fmt.Errorf("write split cue for %s: %w", imageName, err)
		}
		outDir := filepath.Join(staging, fmt.Sprintf("file-%d", i+1))
		var result ports.SplitResult
		var err error
		if len(group.Tracks) < 2 && r.Encoder != nil {
			result, err = r.encodeWholeTrack(ctx, imagePath, outDir)
		} else {
			plan := domain.SplitPlan{CuePath: cuePath, ImagePath: imagePath, WorkDir: dir}
			result, err = r.Splitter.Split(ctx, plan, outDir)
		}
		combined.Log = joinLogs(combined.Log, result.Log)
		combined.Duration += result.Duration
		if err != nil {
			return combined, fmt.Errorf("split %s: %w", imageName, err)
		}
		imageInfo, err := r.inspectSource(ctx, imagePath)
		if err != nil {
			return combined, fmt.Errorf("inspect source image %q: %w", imagePath, err)
		}
		if err := r.VerifySplit(ctx, cuePath, result.OutputFiles, imageInfo.Duration); err != nil {
			return combined, fmt.Errorf("verify %s: %w", imageName, err)
		}
		renamed, err := RenameSplitTracks(result.OutputFiles, group)
		if err != nil {
			return combined, err
		}
		files = append(files, renamed...)
	}
	combined.OutputFiles = files
	return combined, nil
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
