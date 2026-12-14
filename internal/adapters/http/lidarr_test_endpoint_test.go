package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/adapters/lidarr"
	"github.com/marcatos/cuearr/internal/domain"
)

func TestLidarrTestEndpointReportsVersion(t *testing.T) {
	const key = "lidarr-endpoint-key"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/system/status" || r.Header.Get("X-Api-Key") != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"appName":"Lidarr","version":"3.1.6.5079"}`))
	}))
	defer fake.Close()
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey}, LidarrURL: fake.URL, LidarrAPIKey: key}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret"),
		TestLidarr: func(ctx context.Context, url, apiKey string) (string, error) {
			return lidarr.Client{BaseURL: url, APIKey: apiKey, HTTPClient: fake.Client()}.Version(ctx)
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	code, got, raw := postTest(t, ts, "/api/v1/lidarr/test", true)
	if code != http.StatusOK || !got.OK || !strings.Contains(got.Message, "Lidarr 3.1.6.5079") || !strings.Contains(raw, `"version":"3.1.6.5079"`) {
		t.Fatalf("ok test=%d %s", code, raw)
	}
	settings.s.LidarrAPIKey = "lidarr-wrong-key"
	code, got, raw = postTest(t, ts, "/api/v1/lidarr/test", true)
	if code != http.StatusOK || got.OK || strings.Contains(raw, "lidarr-wrong-key") {
		t.Fatalf("bad key test=%d %s", code, raw)
	}
}
