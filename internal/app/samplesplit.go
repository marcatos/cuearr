package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func (r JobRunner) cutImage(
	ctx context.Context,
	imagePath, cuePath string,
	group domain.CueSheet,
	outDir, workDir string,
) (ports.SplitResult, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ports.SplitResult{}, err
	}
	source, info, sampleSplit, err := r.prepareForCut(ctx, imagePath, outDir)
	if err != nil {
		return ports.SplitResult{}, err
	}
	if r.Preflight != nil {
		if err := r.Preflight.Check(ctx, source, outDir); err != nil {
			return ports.SplitResult{}, err
		}
	}
	var result ports.SplitResult
	if !sampleSplit || len(group.Tracks) == 0 {
		plan := domain.SplitPlan{CuePath: cuePath, ImagePath: source, WorkDir: workDir}
		result, err = r.Splitter.Split(ctx, plan, outDir)
		if err != nil {
			return result, err
		}
		result.OutputFiles, err = dropLeadingPregapOutput(result.OutputFiles, group)
		if err != nil {
			return result, err
		}
		info, err = r.inspectSource(ctx, source)
		if err != nil {
			return result, fmt.Errorf("inspect source image %q: %w", source, err)
		}
	} else {
		result, err = r.splitBySamples(ctx, source, group, info, outDir)
		if err != nil {
			return result, err
		}
		if err := r.verifySampleCounts(ctx, result.OutputFiles, group, info); err != nil {
			return result, err
		}
	}
	if err := r.VerifySplit(ctx, cuePath, result.OutputFiles, info.Duration); err != nil {
		return result, err
	}
	digest, err := r.verifySplitPCM(ctx, imagePath, source, cuePath, group, result.OutputFiles, info)
	if err != nil {
		return result, err
	}
	result.Log = joinLogs(result.Log, pcmLogLine(pcmSourcePath(imagePath, source), digest))
	if digest != "" {
		result.PCMVerified = append(result.PCMVerified, ports.PCMDigest{Source: filepath.Base(pcmSourcePath(imagePath, source)), SHA256: digest})
	}
	sheet := group
	if len(sheet.Tracks) == 0 {
		loaded, loadErr := r.cueSheet(cuePath)
		if loadErr != nil {
			return result, loadErr
		}
		sheet = loaded
	}
	renamed, err := RenameSplitTracks(result.OutputFiles, sheet)
	if err != nil {
		return result, err
	}
	result.OutputFiles = renamed
	return result, nil
}

func (r JobRunner) finishEncoded(ctx context.Context, original, imagePath, cuePath string, group domain.CueSheet, outDir string) (ports.SplitResult, error) {
	result, err := r.encodeWholeTrack(ctx, imagePath, outDir)
	if err != nil {
		return result, err
	}
	info, err := r.sourceLayout(ctx, imagePath)
	if err != nil {
		return result, err
	}
	if err := r.VerifySplit(ctx, cuePath, result.OutputFiles, info.Duration); err != nil {
		return result, err
	}
	// The whole image is encoded, so the output must be every source sample.
	digest, err := r.verifyPCM(ctx, pcmSourcePath(original, imagePath), result.OutputFiles, info, 0, info.TotalSamples)
	if err != nil {
		return result, err
	}
	result.Log = joinLogs(result.Log, pcmLogLine(pcmSourcePath(original, imagePath), digest))
	if digest != "" {
		result.PCMVerified = append(result.PCMVerified, ports.PCMDigest{Source: filepath.Base(pcmSourcePath(original, imagePath)), SHA256: digest})
	}
	renamed, err := RenameSplitTracks(result.OutputFiles, group)
	if err != nil {
		return result, err
	}
	result.OutputFiles = renamed
	return result, nil
}

func (r JobRunner) verifySampleCounts(ctx context.Context, files []string, group domain.CueSheet, info ports.FLACInfo) error {
	if r.Inspector == nil {
		return nil
	}
	spans, err := domain.TrackSampleSpans(group, info.SampleRate, info.TotalSamples)
	if err != nil {
		return err
	}
	if len(files) != len(spans) {
		return fmt.Errorf("sample count: %d files for %d spans", len(files), len(spans))
	}
	for i, span := range spans {
		got, err := r.Inspector.Inspect(ctx, files[i])
		if err != nil {
			return fmt.Errorf("count samples track %d: %w", group.Tracks[i].Number, err)
		}
		if got.TotalSamples == 0 {
			continue
		}
		want := span.End - span.Start
		if got.TotalSamples != want {
			return fmt.Errorf("track %d has %d samples, CUE span is %d", group.Tracks[i].Number, got.TotalSamples, want)
		}
	}
	return nil
}

func (r JobRunner) splitBySamples(ctx context.Context, source string, group domain.CueSheet, info ports.FLACInfo, outDir string) (ports.SplitResult, error) {
	if r.SampleSplitter == nil {
		return ports.SplitResult{}, fmt.Errorf("sample-accurate splitter is not configured")
	}
	spans, err := domain.TrackSampleSpans(group, info.SampleRate, info.TotalSamples)
	if err != nil {
		return ports.SplitResult{}, err
	}
	return r.SampleSplitter.SplitSamples(ctx, source, spans, outDir)
}

func (r JobRunner) prepareForCut(ctx context.Context, imagePath, staging string) (string, ports.FLACInfo, bool, error) {
	source := imagePath
	if domain.NeedsTranscode(imagePath) {
		transcoded, err := r.transcodeToFLAC(ctx, imagePath, staging)
		if err != nil {
			return "", ports.FLACInfo{}, false, err
		}
		source = transcoded
	}
	info, layoutErr := r.sourceLayout(ctx, source)
	sampleSplit := layoutErr == nil && knownPCM(info) && !domain.CDAudio(info.SampleRate, info.BitsPerSample, info.Channels)
	if !sampleSplit && strings.EqualFold(filepath.Ext(source), ".wav") {
		rewritten, err := r.prepareWAV(ctx, source, staging)
		if err != nil {
			return "", ports.FLACInfo{}, false, err
		}
		source = rewritten
	}
	return source, info, sampleSplit, nil
}

func knownPCM(info ports.FLACInfo) bool {
	return info.SampleRate > 0 && info.BitsPerSample > 0 && info.Channels > 0 && info.TotalSamples > 0
}

var errLayoutUnavailable = errors.New("audio layout is unavailable")

func (r JobRunner) transcodeToFLAC(ctx context.Context, imagePath, staging string) (string, error) {
	if r.Transcoder == nil {
		return "", fmt.Errorf("ffmpeg is required to decode %s", filepath.Base(imagePath))
	}
	dest := filepath.Join(staging, decodedName(imagePath, ".flac"))
	if err := r.Transcoder.ToFLAC(ctx, imagePath, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func (r JobRunner) sourceLayout(ctx context.Context, path string) (ports.FLACInfo, error) {
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		layout, ok := r.WAVInspector.(ports.AudioLayout)
		if !ok {
			return ports.FLACInfo{}, errLayoutUnavailable
		}
		return layout.Layout(ctx, path)
	}
	if layout, ok := r.Inspector.(ports.AudioLayout); ok {
		return layout.Layout(ctx, path)
	}
	if r.Inspector == nil {
		return ports.FLACInfo{}, fmt.Errorf("audio inspector is unavailable")
	}
	return r.Inspector.Inspect(ctx, path)
}

// dropLeadingPregapOutput removes the extra first file shntool writes for the
// audio before track 1 INDEX 01 (HTOA / pregap) when that audio is dropped.
// With keep, the sheet already starts with a track 0 at 00:00:00 and shntool
// writes no extra file.
func dropLeadingPregapOutput(files []string, group domain.CueSheet) ([]string, error) {
	if len(group.Tracks) == 0 || len(files) != len(group.Tracks)+1 {
		return files, nil
	}
	first := strings.TrimSpace(group.Tracks[0].Index01)
	if first == "" || first == "00:00:00" {
		return files, nil
	}
	if err := os.Remove(files[0]); err != nil {
		return files, fmt.Errorf("remove dropped pregap output: %w", err)
	}
	return files[1:], nil
}
