package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// Skip reasons reported by the Lidarr queue poller.
const (
	QueueSkipNotStuck        = "not_stuck"
	QueueSkipNoOutputPath    = "no_output_path"
	QueueSkipUnmapped        = "unmapped"
	QueueSkipNotCue          = "not_cue"
	QueueSkipAlreadyEnqueued = "already_enqueued"
	QueueSkipEnqueueError    = "enqueue_error"
)

// QueuePollResult counts one poll cycle.
type QueuePollResult struct {
	Items    int
	Enqueued int
	Skipped  map[string]int
}

// QueuePoller finds finished Lidarr downloads that Lidarr could not import
// (importPending/importBlocked/importFailed) and hands their folders to the
// normal scanner. Enqueue must be the idempotent ScanDir path so a folder is
// fingerprinted and deduplicated exactly like a watcher or webhook event.
type QueuePoller struct {
	Reader  ports.LidarrQueueReader
	Enqueue func(ctx context.Context, dir string) (domain.Job, bool, error)
	// Stat defaults to os.Stat. Tests replace it.
	Stat func(string) (os.FileInfo, error)
	Log  *slog.Logger
	Now  func() time.Time

	mu     sync.Mutex
	seen   map[string]string
	status ports.QueuePollStatus
}

// PollOnce reads the whole queue once. A Lidarr error is returned and
// counted; it never panics or stops the caller's loop.
func (p *QueuePoller) PollOnce(ctx context.Context, settings domain.Settings) (QueuePollResult, error) {
	started := time.Now()
	result := QueuePollResult{Skipped: map[string]int{}}
	log := p.logger()
	items, err := p.Reader.Queue(ctx)
	if err != nil {
		p.record(settings, result, err)
		log.Warn("Lidarr queue poll failed",
			"duration_ms", time.Since(started).Milliseconds(),
			"error", redactSecret(err.Error(), settings.LidarrAPIKey),
		)
		return result, err
	}
	result.Items = len(items)
	present := make(map[string]struct{}, len(items))
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			p.record(settings, result, err)
			return result, err
		}
		reason, dir := p.consider(ctx, settings, item)
		if dir != "" {
			present[dir] = struct{}{}
		}
		if reason == "" {
			result.Enqueued++
			continue
		}
		result.Skipped[reason]++
	}
	p.prune(present)
	p.record(settings, result, nil)
	log.Info("Lidarr queue poll finished",
		"items", result.Items,
		"enqueued", result.Enqueued,
		"skipped", skippedTotal(result.Skipped),
		"duration_ms", time.Since(started).Milliseconds(),
	)
	return result, nil
}

// consider returns an empty reason when the item was enqueued, and the local
// directory it resolved to (empty when it never got that far).
func (p *QueuePoller) consider(ctx context.Context, settings domain.Settings, item ports.LidarrQueueItem) (string, string) {
	log := p.logger()
	if !domain.LidarrQueueStuck(item.TrackedDownloadState) {
		return QueueSkipNotStuck, ""
	}
	if item.OutputPath == "" {
		return QueueSkipNoOutputPath, ""
	}
	local, mapped := domain.UnmapLidarrPath(item.OutputPath, settings.LidarrPathMap)
	info, err := p.stat(local)
	if err != nil {
		log.Debug("Lidarr queue item skipped",
			"queue_id", item.ID,
			"reason", QueueSkipUnmapped,
			"mapped", mapped,
		)
		return QueueSkipUnmapped, ""
	}
	dir := filepath.Clean(local)
	if !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	if p.alreadySeen(dir) {
		return QueueSkipAlreadyEnqueued, dir
	}
	job, created, err := p.Enqueue(ctx, dir)
	if err != nil {
		if errors.Is(err, domain.ErrImageNotFound) || errors.Is(err, domain.ErrAmbiguousCue) {
			log.Debug("Lidarr queue item skipped",
				"queue_id", item.ID,
				"reason", QueueSkipNotCue,
				"dir", dir,
			)
			return QueueSkipNotCue, dir
		}
		log.Warn("Lidarr queue item enqueue failed",
			"queue_id", item.ID,
			"dir", dir,
			"error", redactSecret(err.Error(), settings.LidarrAPIKey),
		)
		return QueueSkipEnqueueError, dir
	}
	p.markSeen(dir, job.ID)
	if !created {
		log.Debug("Lidarr queue item already known", "queue_id", item.ID, "job_id", job.ID, "dir", dir)
		return QueueSkipAlreadyEnqueued, dir
	}
	log.Info("job enqueued from Lidarr queue",
		"queue_id", item.ID,
		"state", item.TrackedDownloadState,
		"job_id", job.ID,
		"dir", dir,
	)
	return "", dir
}

// Status returns a copy of the poller counters for diagnostics and metrics.
func (p *QueuePoller) Status() ports.QueuePollStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.status
	out.Skipped = make(map[string]int64, len(p.status.Skipped))
	for key, value := range p.status.Skipped {
		out.Skipped[key] = value
	}
	return out
}

// SetConfigured records the effective interval so status reflects settings
// even before the first poll.
func (p *QueuePoller) SetConfigured(intervalSec int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status.Enabled = intervalSec > 0
	p.status.IntervalSec = intervalSec
}

func (p *QueuePoller) record(settings domain.Settings, result QueuePollResult, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status.Enabled = settings.LidarrQueuePollInterval() > 0
	p.status.IntervalSec = settings.LidarrQueuePollInterval()
	p.status.Polls++
	p.status.LastPollAt = p.now().UTC()
	p.status.ItemsSeen += int64(result.Items)
	p.status.Enqueued += int64(result.Enqueued)
	if p.status.Skipped == nil {
		p.status.Skipped = map[string]int64{}
	}
	for key, value := range result.Skipped {
		p.status.Skipped[key] += int64(value)
	}
	if err != nil {
		p.status.Errors++
		p.status.LastError = redactSecret(err.Error(), settings.LidarrAPIKey)
		return
	}
	p.status.LastError = ""
}

func (p *QueuePoller) alreadySeen(dir string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.seen[dir]
	return ok
}

func (p *QueuePoller) markSeen(dir, jobID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seen == nil {
		p.seen = map[string]string{}
	}
	p.seen[dir] = jobID
}

// prune forgets folders that left the queue, so the cache stays bounded and a
// re-download into the same folder is fingerprinted again.
func (p *QueuePoller) prune(present map[string]struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for dir := range p.seen {
		if _, ok := present[dir]; !ok {
			delete(p.seen, dir)
		}
	}
}

func (p *QueuePoller) stat(path string) (os.FileInfo, error) {
	if p.Stat != nil {
		return p.Stat(path)
	}
	return os.Stat(path)
}

func (p *QueuePoller) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *QueuePoller) logger() *slog.Logger {
	if p.Log != nil {
		return p.Log
	}
	return slog.Default()
}

func skippedTotal(skipped map[string]int) int {
	total := 0
	for _, value := range skipped {
		total += value
	}
	return total
}

func redactSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[REDACTED]")
}
