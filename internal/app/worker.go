package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type Worker struct {
	Store          ports.JobStore
	Splitter       ports.Splitter
	SampleSplitter ports.SampleSplitter
	Encoder        ports.FLACEncoder
	Transcoder     ports.AudioTranscoder
	Inspector      ports.FLACInspector
	WAVInspector   ports.FLACInspector
	Tagger         ports.FLACTagger
	Preflight      ports.JobPreflight
	ReadFile       func(string) ([]byte, error)
	Runtime        *RuntimeConfig
	Importer       *ImportService
	Events         *Events
	OutDir         string
	InPlace        bool
	Log            *slog.Logger
	Interval       time.Duration
	PCM            ports.PCMReader
	PCMMismatches  *PCMMismatchCounter
}

func (w *Worker) logger() *slog.Logger {
	if w.Log != nil {
		return w.Log
	}
	return slog.Default()
}

func (w *Worker) pollInterval() time.Duration {
	if w.Interval > 0 {
		return w.Interval
	}
	return 2 * time.Second
}

func (w *Worker) Run(ctx context.Context) error {
	log := w.logger()
	log.Info("worker start", "interval", w.pollInterval().String())
	defer log.Info("worker stopped")
	if err := w.recoverPublications(ctx, false); err != nil {
		return err
	}
	if recoverer, ok := w.Store.(ports.RunningJobRecoverer); ok {
		recovered, err := recoverer.RecoverRunning(ctx)
		if err != nil {
			return err
		}
		log.Info("worker recovery completed", "requeued_jobs", recovered)
	}

	ticker := time.NewTicker(w.pollInterval())
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.runOnce(ctx); err != nil {
				log.Error("worker tick failed", "error", err)
			}
		}
	}
}

func (w *Worker) runOnce(ctx context.Context) (err error) {
	// A recovery failure must not keep other queued jobs from being claimed.
	if recoverErr := w.recoverPublications(ctx, true); recoverErr != nil {
		defer func() { err = errors.Join(recoverErr, err) }()
	}
	start := time.Now()
	job, err := w.Store.ClaimNextQueued(ctx, time.Now().UTC())
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	log := w.logger()

	splitter, outDir, inPlace := w.Splitter, w.OutDir, w.InPlace
	settings := domain.Settings{}
	if w.Runtime != nil {
		var currentSplitter ports.Splitter
		settings, currentSplitter = w.Runtime.Snapshot()
		splitter, outDir, inPlace = currentSplitter, settings.OutDir, settings.InPlace
	}
	maxAttempts := settings.MaxAttempts()
	if pf, ok := w.Preflight.(*Preflight); ok {
		pf.MinFreeBytes = settings.MinFreeBytes()
	}
	if job.AttemptCount >= maxAttempts {
		job.Status = domain.JobFailed
		job.FinishedAt = time.Now().UTC()
		job.Error = "retry budget exhausted during crash recovery"
		if err := w.Store.Update(ctx, job); err != nil {
			return err
		}
		log.Warn("worker skipped exhausted job",
			"job_id", job.ID,
			"attempt", job.AttemptCount,
			"max_attempts", maxAttempts,
			"total_ms", time.Since(start).Milliseconds(),
		)
		return nil
	}
	log.Info("worker claimed job",
		"job_id", job.ID,
		"next_attempt", job.AttemptCount+1,
		"max_attempts", maxAttempts,
	)
	runner := JobRunner{
		Store: w.Store, Splitter: splitter, SampleSplitter: w.SampleSplitter, Encoder: w.Encoder, Transcoder: w.Transcoder, Inspector: w.Inspector,
		WAVInspector: w.WAVInspector, Tagger: w.Tagger,
		Preflight: w.Preflight, ReadFile: w.ReadFile, Log: log,
		Importer: w.Importer, PCM: w.PCM, PCMMismatches: w.PCMMismatches,
	}
	if w.Runtime != nil {
		runner.Settings = func() domain.Settings {
			settings, _ := w.Runtime.Snapshot()
			return settings
		}
	}
	finished, runErr := runner.RunJob(ctx, job, outDir, inPlace)
	totalMs := time.Since(start).Milliseconds()
	if runErr != nil {
		if errors.Is(runErr, ErrPublicationPending) {
			return runErr
		}
		finished = domain.ApplyAttemptFailure(finished, runErr.Error(), time.Now().UTC(), maxAttempts, settings.RetryBackoff())
		if err := w.Store.Update(ctx, finished); err != nil {
			return err
		}
		log.Warn("worker job attempt failed",
			"job_id", job.ID,
			"attempt", finished.AttemptCount,
			"max_attempts", maxAttempts,
			"requeued", finished.Status == domain.JobQueued,
			"total_ms", totalMs,
			"error", runErr.Error(),
		)
		w.emit(ctx, settings, finished)
		return nil
	}
	log.Info("worker job finished", "job_id", job.ID, "total_ms", totalMs)
	w.emit(ctx, settings, finished)
	return nil
}

func (w *Worker) emit(ctx context.Context, settings domain.Settings, job domain.Job) {
	if w.Events == nil {
		return
	}
	w.Events.AfterJob(ctx, settings, job)
}
