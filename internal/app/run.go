package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func (r JobRunner) RunJob(ctx context.Context, job domain.Job, outDir string, inPlace bool) (resultJob domain.Job, resultErr error) {
	start := time.Now()
	log := r.logger()
	log.Info("run job start", "job_id", job.ID, "engine", r.Splitter.Name(), "cue_path", job.CuePath)
	defer func() {
		log.Info("run job finished",
			"job_id", job.ID,
			"status", resultJob.Status,
			"total_ms", time.Since(start).Milliseconds(),
			"ok", resultErr == nil,
		)
	}()

	stagingBase := outDir
	if inPlace {
		stagingBase = filepath.Dir(job.ImagePath)
	}
	finalOut := filepath.Join(stagingBase, r.albumDir(job))

	running := domain.BeginAttempt(job, time.Now().UTC())
	if err := r.Store.Update(ctx, running); err != nil {
		return job, err
	}
	log.Info("run job attempt started",
		"job_id", job.ID,
		"attempt", running.AttemptCount,
	)

	preflightStart := time.Now()
	if r.Preflight == nil {
		finished := running
		finished.OutDir = finalOut
		return r.failJob(ctx, finished, ports.SplitResult{}, ErrPreflightUnavailable, log)
	}
	if err := r.Preflight.Check(ctx, job.ImagePath, stagingBase); err != nil {
		finished := running
		finished.OutDir = finalOut
		return r.failJob(ctx, finished, ports.SplitResult{}, err, log)
	}
	sheet, sheetErr := r.cueSheet(job.CuePath)
	if sheetErr == nil {
		if err := checkDiscCollision(finalOut, job.ID, sheet); err != nil {
			finished := running
			finished.OutDir = finalOut
			return r.failJob(ctx, finished, ports.SplitResult{}, err, log)
		}
	}
	log.Info("run job preflight passed",
		"job_id", job.ID,
		"duration_ms", time.Since(preflightStart).Milliseconds(),
	)

	stagingStart := time.Now()
	staging, err := PrepareStaging(stagingBase, job.ID)
	if err != nil {
		finished := running
		finished.OutDir = finalOut
		return r.failJob(ctx, finished, ports.SplitResult{}, err, log)
	}
	log.Info("run job staging prepared",
		"job_id", job.ID,
		"staging", staging,
		"duration_ms", time.Since(stagingStart).Milliseconds(),
	)
	cleanup := func(runErr error) error {
		cleanupStart := time.Now()
		cleanupErr := CleanupStaging(staging)
		log.Info("run job staging cleanup finished",
			"job_id", job.ID,
			"duration_ms", time.Since(cleanupStart).Milliseconds(),
			"ok", cleanupErr == nil,
		)
		if cleanupErr != nil {
			return errors.Join(runErr, cleanupErr)
		}
		return runErr
	}

	splitStart := time.Now()
	splitView := job
	if domain.IsEmbeddedCuePath(job.CuePath) {
		// Materialize the embedded sheet in staging; the user's folder is never written.
		extracted, err := r.materializeEmbeddedCue(job.CuePath, staging)
		if err != nil {
			finished := running
			finished.OutDir = finalOut
			return r.failJob(ctx, finished, ports.SplitResult{}, cleanup(err), log)
		}
		splitView.CuePath = extracted
	}
	result, splitErr := r.splitJob(ctx, splitView, staging)
	splitMs := time.Since(splitStart).Milliseconds()
	log.Info("run job split finished", "job_id", job.ID, "duration_ms", splitMs, "ok", splitErr == nil)

	finished := running
	finished.OutDir = finalOut

	if splitErr != nil {
		splitErr = cleanup(splitErr)
		return r.failJob(ctx, finished, result, splitErr, log)
	}

	if len(result.OutputFiles) == 0 {
		runErr := cleanup(errors.New("split produced no output files"))
		return r.failJob(ctx, finished, result, runErr, log)
	}

	stagedFiles := result.OutputFiles
	extras := PublicationExtras{PCMVerified: result.PCMVerified}
	if sheetErr == nil {
		extras.Discs = sortedDiscs(sheetDiscs(sheet))
		extras.DiscTotal = sheet.DiscTotal
		if kept, err := PreviewDiscJoin(finalOut, sheet); err == nil && len(kept) > 0 {
			result.Log = joinLogs(result.Log, discJoinLog(extras.Discs, kept))
		}
	}
	if r.copySidecars() {
		extras.Sidecars = r.stageSidecars(job, staging, stagedFiles, log)
		result.Log = joinLogs(result.Log, sidecarLog(extras.Sidecars))
	}
	result.OutputFiles = publishedPaths(finalOut, stagedFiles)
	finished.Status = domain.JobPublishing
	finished.Log = buildJobLog(result)
	if err := r.Store.Update(ctx, finished); err != nil {
		persistErr := fmt.Errorf("persist publication intent: %w", err)
		runErr := cleanup(persistErr)
		return r.failJob(ctx, finished, result, runErr, log)
	}

	published, err := PublishTracksWith(staging, finalOut, job.ID, stagedFiles, PublishReplaceDir, extras)
	if err != nil {
		runErr := cleanup(err)
		return r.failJob(ctx, finished, result, runErr, log)
	}
	result.OutputFiles = published
	if err := cleanup(nil); err != nil {
		return finished, errors.Join(ErrPublicationPending, err)
	}
	completed := finished
	completed.Status = domain.JobCompleted
	completed.FinishedAt = time.Now().UTC()
	if err := r.Store.Update(ctx, completed); err != nil {
		return finished, errors.Join(ErrPublicationPending, err)
	}
	finished = completed

	if r.Importer != nil {
		settings := domain.Settings{}
		if r.Settings != nil {
			settings = r.Settings()
		}
		imported, importErr := r.Importer.AfterSplitComplete(ctx, finished, settings)
		finished = imported
		if importErr != nil {
			log.Warn("post-split import failed without failing completed job",
				"job_id", job.ID,
				"import_status", finished.ImportStatus,
				"error", importErr.Error(),
			)
		}
	}

	log.Info("run job completed",
		"job_id", job.ID,
		"output_files", len(result.OutputFiles),
		"split_duration_ms", splitMs,
	)
	return finished, nil
}

func (r JobRunner) copySidecars() bool {
	return r.Settings != nil && r.Settings().CopySidecarAssets
}

// stageSidecars copies allowlisted artwork and rip logs from the album's
// source folder into staging. Problems are logged and never fail the job.
func (r JobRunner) stageSidecars(job domain.Job, staging string, tracks []string, log *slog.Logger) SidecarResult {
	reserved := make([]string, 0, len(tracks))
	for _, t := range tracks {
		reserved = append(reserved, filepath.Base(t))
	}
	res, err := StageSidecarsWithArtwork(filepath.Dir(job.ImagePath), staging, reserved, r.Settings().CopyArtworkDirs)
	if err != nil {
		log.Warn("sidecar copy skipped", "job_id", job.ID, "error", err.Error())
		return SidecarResult{Skipped: []SidecarSkip{{Name: filepath.Base(filepath.Dir(job.ImagePath)), Reason: "source folder unreadable"}}}
	}
	log.Info("sidecars staged", "job_id", job.ID, "copied", res.Copied, "skipped", len(res.Skipped))
	return res
}

func (r JobRunner) inspectSource(ctx context.Context, path string) (ports.FLACInfo, error) {
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		if r.WAVInspector == nil {
			return ports.FLACInfo{}, errors.New("WAV source inspector is unavailable")
		}
		return r.WAVInspector.Inspect(ctx, path)
	}
	return r.Inspector.Inspect(ctx, path)
}

func (r JobRunner) failJob(
	ctx context.Context,
	finished domain.Job,
	result ports.SplitResult,
	runErr error,
	log *slog.Logger,
) (domain.Job, error) {
	finished.FinishedAt = time.Now().UTC()
	finished.Status = domain.JobFailed
	finished.Error = runErr.Error()
	finished.Log = buildJobLog(result)
	if err := r.Store.Update(ctx, finished); err != nil {
		return finished, err
	}
	log.Warn("run job failed", "job_id", finished.ID, "error", runErr.Error())
	return finished, runErr
}

func (r JobRunner) albumDir(job domain.Job) string {
	sheet, err := r.cueSheet(job.CuePath)
	if err == nil {
		if dir, ok := domain.AlbumDir(sheet); ok {
			return dir
		}
	}
	return albumOutputKey(job)
}

// readCue returns the bytes of a CUE sheet. A job whose CuePath is a FLAC or
// WavPack image reads the sheet embedded in that image.
func (r JobRunner) readCue(cuePath string) ([]byte, error) {
	if domain.IsEmbeddedCuePath(cuePath) {
		return domain.ReadEmbeddedCueSheet(cuePath)
	}
	readFile := r.ReadFile
	if readFile == nil {
		readFile = os.ReadFile
	}
	return readFile(cuePath)
}

func (r JobRunner) materializeEmbeddedCue(flacPath, staging string) (string, error) {
	data, err := domain.ReadEmbeddedCueSheet(flacPath)
	if err != nil {
		return "", fmt.Errorf("read embedded CUE %q: %w", flacPath, err)
	}
	dest := filepath.Join(staging, "embedded.cue")
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return "", fmt.Errorf("write embedded CUE: %w", err)
	}
	return dest, nil
}

func (r JobRunner) cueSheet(cuePath string) (domain.CueSheet, error) {
	data, err := r.readCue(cuePath)
	if err != nil {
		return domain.CueSheet{}, fmt.Errorf("read CUE %q: %w", cuePath, err)
	}
	sheet, err := domain.ParseCue(data)
	if err != nil {
		return domain.CueSheet{}, fmt.Errorf("parse CUE %q: %w", cuePath, err)
	}
	return sheet.WithDiscHint(cuePath), nil
}

func albumOutputKey(job domain.Job) string {
	key := strings.TrimSpace(job.Fingerprint)
	if key != "" {
		safe := true
		for _, r := range key {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') &&
				(r < '0' || r > '9') && r != '-' && r != '_' {
				safe = false
				break
			}
		}
		if safe {
			return key
		}
	}
	sum := sha256.Sum256([]byte(job.CuePath + "\x00" + job.ImagePath + "\x00" + key))
	return fmt.Sprintf("album-%x", sum[:8])
}

func buildJobLog(result ports.SplitResult) string {
	var b strings.Builder
	if result.Log != "" {
		b.WriteString(result.Log)
	}
	if len(result.OutputFiles) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("output files:\n")
		for _, f := range result.OutputFiles {
			b.WriteString(fmt.Sprintf("- %s\n", f))
		}
	}
	return strings.TrimSpace(b.String())
}
