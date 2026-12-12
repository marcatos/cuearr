package app_test

import (
	"context"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type recordNotifier struct {
	events []string
}

func (r *recordNotifier) Notify(_ context.Context, _, _ string, notice ports.JobNotice) (ports.WebhookDelivery, error) {
	r.events = append(r.events, notice.Event)
	return ports.WebhookDelivery{Attempts: 1}, nil
}

type recordPlex struct {
	calls []string
}

func (r *recordPlex) RefreshPath(_ context.Context, _, _, section, path string) error {
	r.calls = append(r.calls, section+" "+path)
	return nil
}

func TestEvents_CompletedAndImportedCanRefreshPlex(t *testing.T) {
	hooks := &recordNotifier{}
	plex := &recordPlex{}
	events := app.Events{Webhook: hooks, Plex: plex}
	job := domain.Job{
		ID: "job-1", Status: domain.JobCompleted, ImportStatus: domain.ImportImported,
		OutDir: "/out/Artist - Album",
	}
	events.AfterJob(context.Background(), domain.Settings{
		WebhookURL: "http://hooks.example/cue", PlexRefreshEnabled: true,
		PlexURL: "http://plex.example", PlexSection: "4", PlexToken: "secret",
		PlexPathFrom: "/out", PlexPathTo: "/data/music",
	}, job)
	if len(hooks.events) != 2 || hooks.events[0] != "completed" || hooks.events[1] != "imported" {
		t.Fatalf("events=%v", hooks.events)
	}
	// Lidarr moved the tracks away from /out/Artist - Album: Plex gets a full
	// section refresh (empty path) instead of a scan of the stale folder.
	if len(plex.calls) != 1 || plex.calls[0] != "4 " {
		t.Fatalf("plex=%v", plex.calls)
	}
}

func TestEvents_QueuedRetryDoesNotNotify(t *testing.T) {
	hooks := &recordNotifier{}
	events := app.Events{Webhook: hooks}
	events.AfterJob(context.Background(), domain.Settings{WebhookURL: "http://hooks.example/cue"}, domain.Job{
		ID: "job-1", Status: domain.JobQueued, ImportStatus: domain.ImportNone,
	})
	if len(hooks.events) != 0 {
		t.Fatalf("events=%v", hooks.events)
	}
}

func TestEvents_SkipsWebhookWhenURLEmpty(t *testing.T) {
	hooks := &recordNotifier{}
	events := app.Events{Webhook: hooks}
	events.AfterJob(context.Background(), domain.Settings{}, domain.Job{
		ID: "job-1", Status: domain.JobCompleted, ImportStatus: domain.ImportFailed, OutDir: "/out/Album",
	})
	if len(hooks.events) != 0 {
		t.Fatalf("events=%v", hooks.events)
	}
}

func TestEvents_SkipsPlexWhenDisabled(t *testing.T) {
	plex := &recordPlex{}
	events := app.Events{Plex: plex}
	events.AfterJob(context.Background(), domain.Settings{}, domain.Job{
		ID: "job-1", Status: domain.JobCompleted, ImportStatus: domain.ImportImported, OutDir: "/out/Album",
	})
	if len(plex.calls) != 0 {
		t.Fatalf("plex=%v", plex.calls)
	}
}
