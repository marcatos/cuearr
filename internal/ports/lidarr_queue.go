package ports

import (
	"context"
	"time"
)

// LidarrQueueItem is the subset of one Lidarr /api/v1/queue record Cuearr reads.
type LidarrQueueItem struct {
	ID                    int
	DownloadID            string
	Title                 string
	Status                string
	TrackedDownloadStatus string
	TrackedDownloadState  string
	OutputPath            string
}

// LidarrQueueReader lists every record in Lidarr's download queue.
type LidarrQueueReader interface {
	Queue(ctx context.Context) ([]LidarrQueueItem, error)
}

// QueuePollStatus is the process-lifetime state of the Lidarr queue poller.
// Counters reset when Cuearr restarts.
type QueuePollStatus struct {
	Enabled     bool             `json:"enabled"`
	IntervalSec int              `json:"interval_sec"`
	Polls       int64            `json:"polls"`
	Errors      int64            `json:"errors"`
	ItemsSeen   int64            `json:"items_seen"`
	Enqueued    int64            `json:"enqueued"`
	Skipped     map[string]int64 `json:"skipped"`
	LastPollAt  time.Time        `json:"last_poll_at,omitzero"`
	LastError   string           `json:"last_error,omitempty"`
}
