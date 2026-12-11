package app

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// Events sends optional webhook and Plex notices. Failures are logged only.
type Events struct {
	Webhook ports.JobNotifier
	Plex    ports.LibraryRefresher
	Log     *slog.Logger
}

func (e Events) AfterJob(ctx context.Context, settings domain.Settings, job domain.Job) {
	if job.Status == domain.JobCompleted {
		e.webhook(ctx, settings, "completed", job)
	}
	if job.Status == domain.JobFailed {
		e.webhook(ctx, settings, "failed", job)
	}
	if job.ImportStatus != domain.ImportImported {
		return
	}
	e.webhook(ctx, settings, "imported", job)
	if !settings.PlexRefreshEnabled || e.Plex == nil {
		return
	}
	if strings.TrimSpace(settings.PlexURL) == "" || strings.TrimSpace(settings.PlexSection) == "" {
		e.logger().Warn("plex refresh skipped", "job_id", job.ID, "reason", "url or section empty")
		return
	}
	start := time.Now()
	err := e.Plex.RefreshPath(ctx, settings.PlexURL, settings.PlexToken, settings.PlexSection, settings.PlexPath(job.OutDir))
	if err != nil {
		e.logger().Error("plex refresh failed", "job_id", job.ID, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return
	}
	e.logger().Info("plex refresh finished", "job_id", job.ID, "duration_ms", time.Since(start).Milliseconds())
}

func (e Events) webhook(ctx context.Context, settings domain.Settings, event string, job domain.Job) {
	if e.Webhook == nil || strings.TrimSpace(settings.WebhookURL) == "" {
		return
	}
	notice := ports.JobNotice{
		Event:        event,
		JobID:        job.ID,
		Status:       job.Status,
		ImportStatus: job.ImportStatus,
		OutputDir:    job.OutDir,
		Error:        job.Error,
		At:           time.Now().UTC(),
	}
	start := time.Now()
	err := e.Webhook.Notify(ctx, settings.WebhookURL, notice)
	if err != nil {
		e.logger().Error("webhook failed", "event", event, "job_id", job.ID, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return
	}
	e.logger().Info("webhook finished", "event", event, "job_id", job.ID, "duration_ms", time.Since(start).Milliseconds())
}

func (e Events) logger() *slog.Logger {
	if e.Log != nil {
		return e.Log
	}
	return slog.Default()
}
