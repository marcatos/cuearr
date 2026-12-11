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
	TestLidarr      func(ctx context.Context, url, apiKey string) error
	// QueuePollStatus reports the Lidarr queue poller counters. Nil hides them.
	QueuePollStatus func() ports.QueuePollStatus
	// MediaRefreshCounts reports media-server refresh outcomes by server and
	// result ("ok", "failed", "skipped"). Nil hides them.
	MediaRefreshCounts func() map[string]map[string]int64
}
