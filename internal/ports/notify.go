package ports

import (
	"context"
	"time"
)

// JobNotice is the outbound event for a finished split or import.
type JobNotice struct {
	Event        string    `json:"event"`
	JobID        string    `json:"job_id"`
	Status       string    `json:"status"`
	ImportStatus string    `json:"import_status"`
	OutputDir    string    `json:"output_dir"`
	Error        string    `json:"error,omitempty"`
	At           time.Time `json:"at"`
}

// JobNotifier delivers one job notice. A transport error must not fail the job.
type JobNotifier interface {
	Notify(ctx context.Context, url string, notice JobNotice) error
}

// LibraryRefresher asks a media server to rescan one directory.
type LibraryRefresher interface {
	RefreshPath(ctx context.Context, baseURL, token, section, path string) error
}

// MediaPathRefresher asks a media server (Jellyfin) to pick up one folder.
type MediaPathRefresher interface {
	RefreshPath(ctx context.Context, baseURL, apiKey, path string) error
}

// LibraryScanner starts a full library scan on a Subsonic server (Navidrome).
type LibraryScanner interface {
	StartScan(ctx context.Context, baseURL, username, password string) error
}
