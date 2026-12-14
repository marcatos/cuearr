package app

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// Media refresh results counted by MediaRefreshCounter.
const (
	RefreshOK      = "ok"
	RefreshFailed  = "failed"
	RefreshSkipped = "skipped"
)

// Events sends optional webhook and media-server notices (Plex, Jellyfin,
// Navidrome). Failures are logged and counted only; they never change the
// job's split or import status.
type Events struct {
	Webhook   ports.JobNotifier
	Plex      ports.LibraryRefresher
	Jellyfin  ports.MediaPathRefresher
	Navidrome ports.LibraryScanner
	Counts    *MediaRefreshCounter
	// Deliveries counts webhook outcomes and keeps recent failures; nil is fine.
	Deliveries *WebhookDeliveries
	Log        *slog.Logger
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
	e.refreshPlex(ctx, settings, job)
	e.refreshJellyfin(ctx, settings, job)
	e.refreshNavidrome(ctx, settings, job)
}

func (e Events) refreshPlex(ctx context.Context, settings domain.Settings, job domain.Job) {
	if !settings.PlexRefreshEnabled || e.Plex == nil {
		return
	}
	if strings.TrimSpace(settings.PlexURL) == "" || strings.TrimSpace(settings.PlexSection) == "" {
		e.logger().Warn("plex refresh skipped", "job_id", job.ID, "reason", "url or section empty")
		e.Counts.Add("plex", RefreshSkipped)
		return
	}
	e.run("plex", job, func() error {
		return e.Plex.RefreshPath(ctx, settings.PlexURL, settings.PlexToken, settings.PlexSection, PlexRefreshPath(settings, job))
	})
}

// PlexRefreshPath picks the folder Cuearr reports to Plex. An empty result
// means "scan the whole section" (GET /library/sections/<id>/refresh with no
// path query).
//
// After a Lidarr import the published folder is stale: Lidarr moved the tracks
// out of the Cuearr output folder into its own root folder, so a targeted scan
// of the old path finds nothing. A Lidarr-imported job therefore asks for a
// full section refresh. Any other job keeps the targeted scan, rewritten by
// plex_path_from/to.
func PlexRefreshPath(settings domain.Settings, job domain.Job) string {
	if job.ImportStatus == domain.ImportImported {
		return ""
	}
	return settings.PlexPath(job.OutDir)
}

func (e Events) refreshJellyfin(ctx context.Context, settings domain.Settings, job domain.Job) {
	if !settings.JellyfinRefreshEnabled || e.Jellyfin == nil {
		return
	}
	if strings.TrimSpace(settings.JellyfinURL) == "" || settings.JellyfinAPIKey == "" {
		e.logger().Warn("jellyfin refresh skipped", "job_id", job.ID, "reason", "url or api key empty")
		e.Counts.Add("jellyfin", RefreshSkipped)
		return
	}
	path := JellyfinRefreshPath(settings, job)
	e.run("jellyfin", job, func() error {
		return e.Jellyfin.RefreshPath(ctx, settings.JellyfinURL, settings.JellyfinAPIKey, path)
	})
}

// JellyfinRefreshPath picks the folder Cuearr reports to Jellyfin. An empty
// result means "refresh the whole library" (POST /Library/Refresh).
//
// After a Lidarr import the published folder is stale: DownloadedAlbumsScan
// moves the tracks out of the Cuearr output folder into Lidarr's own root
// folder under a name Cuearr does not know. A targeted /Library/Media/Updated
// for the old folder makes Jellyfin scan an empty path and index nothing, so a
// Lidarr-imported job always asks for a full library refresh. Any other job
// (the output folder is where the tracks stay) keeps the targeted update,
// rewritten by jellyfin_path_from/to, with /Library/Refresh as fallback.
func JellyfinRefreshPath(settings domain.Settings, job domain.Job) string {
	if job.ImportStatus == domain.ImportImported {
		return ""
	}
	return settings.JellyfinPath(job.OutDir)
}

func (e Events) refreshNavidrome(ctx context.Context, settings domain.Settings, job domain.Job) {
	if !settings.NavidromeRefreshEnabled || e.Navidrome == nil {
		return
	}
	if strings.TrimSpace(settings.NavidromeURL) == "" || settings.NavidromeUsername == "" || settings.NavidromePassword == "" {
		e.logger().Warn("navidrome scan skipped", "job_id", job.ID, "reason", "url or credentials empty")
		e.Counts.Add("navidrome", RefreshSkipped)
		return
	}
	e.run("navidrome", job, func() error {
		return e.Navidrome.StartScan(ctx, settings.NavidromeURL, settings.NavidromeUsername, settings.NavidromePassword)
	})
}

func (e Events) run(server string, job domain.Job, call func() error) {
	start := time.Now()
	if err := call(); err != nil {
		e.logger().Error(server+" refresh failed", "job_id", job.ID, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		e.Counts.Add(server, RefreshFailed)
		return
	}
	e.logger().Info(server+" refresh finished", "job_id", job.ID, "duration_ms", time.Since(start).Milliseconds())
	e.Counts.Add(server, RefreshOK)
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
	delivery, err := e.Webhook.Notify(ctx, settings.WebhookURL, settings.WebhookSecret, notice)
	e.Deliveries.Record(event, job.ID, settings.WebhookURL, delivery, err)
	if err != nil {
		e.logger().Error("webhook failed", "event", event, "job_id", job.ID, "delivery_id", delivery.DeliveryID, "attempts", delivery.Attempts, "status", delivery.StatusCode, "error_class", delivery.ErrorClass, "duration_ms", time.Since(start).Milliseconds())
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

// MediaRefreshCounter counts media-server refresh outcomes since start.
// A nil counter ignores Add.
type MediaRefreshCounter struct {
	mu     sync.Mutex
	counts map[string]map[string]int64
}

func (c *MediaRefreshCounter) Add(server, result string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.counts == nil {
		c.counts = map[string]map[string]int64{}
	}
	if c.counts[server] == nil {
		c.counts[server] = map[string]int64{}
	}
	c.counts[server][result]++
}

// Snapshot returns a copy of the counters.
func (c *MediaRefreshCounter) Snapshot() map[string]map[string]int64 {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]map[string]int64, len(c.counts))
	for server, results := range c.counts {
		out[server] = make(map[string]int64, len(results))
		for result, n := range results {
			out[server][result] = n
		}
	}
	return out
}
