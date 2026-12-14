package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/domain"
)

func watchDirsServer(t *testing.T, stored []string, env []string) (*memSettingsStore, func(body string) int) {
	t.Helper()
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey}, WatchDirs: stored}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings,
		SessionSecret: []byte("test-session-secret"), WatchDirs: env,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return settings, func(body string) int {
		req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/settings", strings.NewReader(body))
		req.Header.Set("X-Api-Key", testAPIKey)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.ReadAll(resp.Body)
		return resp.StatusCode
	}
}

// Live test on v0.12.1: CUEARR_WATCH_DIRS=/watch, fresh DB, first PUT without
// watch_dirs -> watcher stopped with 0 dirs.
func TestPutSettingsWithoutWatchDirsKeepsEnvWatchDirs(t *testing.T) {
	settings, put := watchDirsServer(t, nil, []string{"/watch"})
	if code := put(`{"engine":"shntool","jellyfin_refresh_enabled":true}`); code != http.StatusOK {
		t.Fatalf("put=%d", code)
	}
	if !slices.Equal(settings.s.WatchDirs, []string{"/watch"}) {
		t.Fatalf("watch_dirs=%v, want the CUEARR_WATCH_DIRS list", settings.s.WatchDirs)
	}
	if code := put(`{"engine":"shntool","watch_dirs":null}`); code != http.StatusOK || !slices.Equal(settings.s.WatchDirs, []string{"/watch"}) {
		t.Fatalf("null watch_dirs: code=%d dirs=%v", code, settings.s.WatchDirs)
	}
}

func TestPutSettingsWithoutWatchDirsKeepsStoredWatchDirs(t *testing.T) {
	settings, put := watchDirsServer(t, []string{"/stored"}, []string{"/env"})
	if code := put(`{"engine":"shntool"}`); code != http.StatusOK {
		t.Fatalf("put=%d", code)
	}
	if !slices.Equal(settings.s.WatchDirs, []string{"/stored"}) {
		t.Fatalf("watch_dirs=%v", settings.s.WatchDirs)
	}
}

func TestPutSettingsExplicitWatchDirsReplaceOrClear(t *testing.T) {
	settings, put := watchDirsServer(t, []string{"/stored"}, []string{"/env"})
	if code := put(`{"engine":"shntool","watch_dirs":["/a","/b"]}`); code != http.StatusOK || !slices.Equal(settings.s.WatchDirs, []string{"/a", "/b"}) {
		t.Fatalf("replace: code=%d dirs=%v", code, settings.s.WatchDirs)
	}
	if code := put(`{"engine":"shntool","watch_dirs":[]}`); code != http.StatusOK || len(settings.s.WatchDirs) != 0 {
		t.Fatalf("explicit [] must clear: code=%d dirs=%v", code, settings.s.WatchDirs)
	}
}
