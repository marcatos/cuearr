package httpapi

import (
	"context"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type Deps struct {
	Context         context.Context
	Jobs            ports.JobStore
	Settings        ports.SettingsStore
	Version         string
	Engine          string
	WatchDirs       []string
	CookieSecure    bool
	SessionSecret   []byte
	ApplySettings   func(ctx context.Context, settings domain.Settings) error
	RuntimeSettings func() domain.Settings
	CreateJob       func(ctx context.Context, path string) (domain.Job, bool, error)
	RequestImport   func(ctx context.Context, jobID string) (domain.Job, error)
	ScanWatch       func(ctx context.Context) error
	CheckSQLite     func(ctx context.Context) error
	CheckShntool    func(ctx context.Context) error
	CheckMetaflac   func(ctx context.Context) error
	// TestLidarr checks a Lidarr URL and API key and returns the Lidarr
	// version (empty when Lidarr did not report one).
	TestLidarr func(ctx context.Context, url, apiKey string) (string, error)
	// TestJellyfin checks a Jellyfin URL and API key and returns a short
	// server description ("name version") for the Settings page.
	TestJellyfin func(ctx context.Context, url, apiKey string) (string, error)
	// TestNavidrome checks a Navidrome URL and Subsonic credentials.
	TestNavidrome func(ctx context.Context, url, username, password string) error
	// QueuePollStatus reports the Lidarr queue poller counters. Nil hides them.
	QueuePollStatus func() ports.QueuePollStatus
	// MediaRefreshCounts reports media-server refresh outcomes by server and
	// result ("ok", "failed", "skipped"). Nil hides them.
	MediaRefreshCounts func() map[string]map[string]int64
	// PCMMismatches reports bit-exact split verification failures since start.
	PCMMismatches func() int64
	// WebhookDeliveries reports webhook outcomes by event and result ("ok",
	// "retried_ok", "failed"). Nil hides them.
	WebhookDeliveries func() map[string]map[string]int64
	// WebhookFailures lists recent failed webhook deliveries (host only).
	WebhookFailures func() []ports.WebhookFailure
}
