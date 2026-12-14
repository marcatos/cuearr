package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

type fakeJellyfin struct {
	calls    int
	url, key string
	path     string
	err      error
}

func (f *fakeJellyfin) RefreshPath(_ context.Context, baseURL, apiKey, path string) error {
	f.calls++
	f.url, f.key, f.path = baseURL, apiKey, path
	return f.err
}

type fakeNavidrome struct {
	calls int
	user  string
	err   error
}

func (f *fakeNavidrome) StartScan(_ context.Context, _, username, _ string) error {
	f.calls++
	f.user = username
	return f.err
}

type countingPlex struct{ calls int }

func (p *countingPlex) RefreshPath(context.Context, string, string, string, string) error {
	p.calls++
	return errors.New("plex down")
}

func TestEventsRefreshAllMediaServersBestEffort(t *testing.T) {
	jf := &fakeJellyfin{err: errors.New("jellyfin down")}
	nd := &fakeNavidrome{}
	plex := &countingPlex{}
	counts := &app.MediaRefreshCounter{}
	events := app.Events{Plex: plex, Jellyfin: jf, Navidrome: nd, Counts: counts}
	settings := domain.Settings{
		PlexRefreshEnabled: true, PlexURL: "http://plex", PlexSection: "1",
		JellyfinRefreshEnabled: true, JellyfinURL: "http://jf", JellyfinAPIKey: "k",
		JellyfinPathFrom: "/out", JellyfinPathTo: "/media/music",
		NavidromeRefreshEnabled: true, NavidromeURL: "http://nd", NavidromeUsername: "admin", NavidromePassword: "pw",
	}
	job := domain.Job{ID: "j", Status: domain.JobCompleted, ImportStatus: domain.ImportImported, OutDir: "/out/A/B"}
	events.AfterJob(context.Background(), settings, job)
	if plex.calls != 1 || jf.calls != 1 || nd.calls != 1 {
		t.Fatalf("calls plex=%d jf=%d nd=%d (a failing server must not stop the others)", plex.calls, jf.calls, nd.calls)
	}
	// Lidarr moved the tracks away from /out/A/B: Jellyfin gets a full
	// library refresh (empty path) instead of a scan of the stale folder.
	if jf.path != "" || nd.user != "admin" {
		t.Fatalf("jellyfin path=%q navidrome user=%q", jf.path, nd.user)
	}
	got := counts.Snapshot()
	if got["plex"]["failed"] != 1 || got["jellyfin"]["failed"] != 1 || got["navidrome"]["ok"] != 1 {
		t.Fatalf("counts=%v", got)
	}
}

func TestEventsMediaRefreshOnlyAfterImportAndWhenConfigured(t *testing.T) {
	jf := &fakeJellyfin{}
	nd := &fakeNavidrome{}
	counts := &app.MediaRefreshCounter{}
	events := app.Events{Jellyfin: jf, Navidrome: nd, Counts: counts}
	settings := domain.Settings{
		JellyfinRefreshEnabled: true, JellyfinURL: "http://jf", // no API key
		NavidromeRefreshEnabled: false, NavidromeURL: "http://nd", NavidromeUsername: "u", NavidromePassword: "p",
	}
	events.AfterJob(context.Background(), settings, domain.Job{ID: "a", Status: domain.JobCompleted, ImportStatus: domain.ImportRequested})
	if jf.calls != 0 || nd.calls != 0 {
		t.Fatal("refresh before import")
	}
	events.AfterJob(context.Background(), settings, domain.Job{ID: "b", Status: domain.JobCompleted, ImportStatus: domain.ImportImported})
	if jf.calls != 0 || nd.calls != 0 {
		t.Fatalf("refresh with missing key or disabled server: jf=%d nd=%d", jf.calls, nd.calls)
	}
	if counts.Snapshot()["jellyfin"]["skipped"] != 1 {
		t.Fatalf("counts=%v", counts.Snapshot())
	}
	// A nil counter must be safe.
	app.Events{Jellyfin: jf}.AfterJob(context.Background(), domain.Settings{JellyfinRefreshEnabled: true, JellyfinURL: "http://jf", JellyfinAPIKey: "k"},
		domain.Job{ID: "c", ImportStatus: domain.ImportImported})
	if jf.calls != 1 {
		t.Fatalf("jf calls=%d", jf.calls)
	}
}

func TestJellyfinRefreshPathAfterLidarrImportIsLibraryRefresh(t *testing.T) {
	settings := domain.Settings{JellyfinPathFrom: "/out", JellyfinPathTo: "/media/music"}
	imported := domain.Job{ID: "j", Status: domain.JobCompleted, ImportStatus: domain.ImportImported, OutDir: "/out/A/B"}
	if got := app.JellyfinRefreshPath(settings, imported); got != "" {
		t.Fatalf("lidarr-imported job: path=%q, want empty (POST /Library/Refresh)", got)
	}
}

func TestJellyfinRefreshPathWithoutLidarrImportIsTargeted(t *testing.T) {
	settings := domain.Settings{JellyfinPathFrom: "/out", JellyfinPathTo: "/media/music"}
	for _, status := range []string{domain.ImportNone, domain.ImportSkipped} {
		job := domain.Job{ID: "j", Status: domain.JobCompleted, ImportStatus: status, OutDir: "/out/A/B"}
		if got := app.JellyfinRefreshPath(settings, job); got != "/media/music/A/B" {
			t.Fatalf("import=%s: path=%q, want rewritten /media/music/A/B", status, got)
		}
	}
}

func TestPlexRefreshPathAfterLidarrImportIsSectionRefresh(t *testing.T) {
	settings := domain.Settings{PlexPathFrom: "/out", PlexPathTo: "/data/music"}
	imported := domain.Job{ID: "j", Status: domain.JobCompleted, ImportStatus: domain.ImportImported, OutDir: "/out/A/B"}
	if got := app.PlexRefreshPath(settings, imported); got != "" {
		t.Fatalf("lidarr-imported job: path=%q, want empty (full section refresh)", got)
	}
}

func TestPlexRefreshPathWithoutLidarrImportIsTargeted(t *testing.T) {
	settings := domain.Settings{PlexPathFrom: "/out", PlexPathTo: "/data/music"}
	for _, status := range []string{domain.ImportNone, domain.ImportSkipped} {
		job := domain.Job{ID: "j", Status: domain.JobCompleted, ImportStatus: status, OutDir: "/out/A/B"}
		if got := app.PlexRefreshPath(settings, job); got != "/data/music/A/B" {
			t.Fatalf("import=%s: path=%q, want rewritten /data/music/A/B", status, got)
		}
	}
}
