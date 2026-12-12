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

// WebhookDelivery describes how one notice went out: the delivery id sent in
// X-Cuearr-Delivery (the same on every retry), the attempts made, the last
// HTTP status (0 when no response arrived) and, on failure, a short error
// class ("http_status", "timeout", "connection_refused", "dns", "tls",
// "network", "canceled") that never carries the URL.
type WebhookDelivery struct {
	DeliveryID string
	Attempts   int
	StatusCode int
	ErrorClass string
}

// WebhookFailure is one failed delivery kept in memory for diagnostics. Host
// is the URL host only: never the path, query, userinfo or the secret.
type WebhookFailure struct {
	At         time.Time `json:"at"`
	Event      string    `json:"event"`
	JobID      string    `json:"job_id"`
	DeliveryID string    `json:"delivery_id"`
	Host       string    `json:"host"`
	StatusCode int       `json:"status_code,omitempty"`
	ErrorClass string    `json:"error_class"`
	Attempts   int       `json:"attempts"`
}

// JobNotifier delivers one job notice. A transport error must not fail the job.
// A non-empty secret signs the POST (see notify.Webhook).
type JobNotifier interface {
	Notify(ctx context.Context, url, secret string, notice JobNotice) (WebhookDelivery, error)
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
