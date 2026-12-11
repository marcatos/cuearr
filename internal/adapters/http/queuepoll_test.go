package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestQueuePollerStatusInMetricsAndDiagnostics(t *testing.T) {
	const lidarrKey = "lidarr-key-should-not-leak"
	settings := &memSettingsStore{s: domain.Settings{
		Auth:                       domain.AuthSettings{APIKey: testAPIKey},
		MetricsEnabled:             true,
		LidarrAPIKey:               lidarrKey,
		LidarrQueuePollIntervalSec: 45,
	}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret"),
		QueuePollStatus: func() ports.QueuePollStatus {
			return ports.QueuePollStatus{
				Enabled: true, IntervalSec: 45, Polls: 3, Errors: 1, Enqueued: 2,
				Skipped:   map[string]int64{"not_cue": 4},
				LastError: "Lidarr returned HTTP 500: key " + lidarrKey,
			}
		},
		MediaRefreshCounts: func() map[string]map[string]int64 {
			return map[string]map[string]int64{"plex": {"ok": 2}}
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	get := func(path string) string {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		req.Header.Set("X-Api-Key", testAPIKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, resp.StatusCode, body)
		}
		return string(body)
	}
	metrics := get("/api/v1/metrics")
	for _, want := range []string{
		"cuearr_lidarr_queue_poller_enabled 1",
		"cuearr_lidarr_queue_polls_total 3",
		"cuearr_lidarr_queue_poll_errors_total 1",
		"cuearr_lidarr_queue_enqueued_total 2",
		`cuearr_lidarr_queue_skipped_total{reason="not_cue"} 4`,
		`cuearr_media_refresh_total{server="plex",result="ok"} 2`,
	} {
		if !strings.Contains(metrics, want) {
			t.Fatalf("metrics missing %q:\n%s", want, metrics)
		}
	}
	diag := get("/api/v1/diagnostics")
	if strings.Contains(diag, lidarrKey) {
		t.Fatal("diagnostics leaked the Lidarr API key")
	}
	var parsed struct {
		Poller *ports.QueuePollStatus `json:"lidarr_queue_poller"`
	}
	if err := json.Unmarshal([]byte(diag), &parsed); err != nil || parsed.Poller == nil || parsed.Poller.Polls != 3 {
		t.Fatalf("diagnostics poller=%+v err=%v", parsed.Poller, err)
	}
	if !strings.Contains(get("/api/v1/settings"), `"lidarr_queue_poll_interval_sec":45`) {
		t.Fatal("settings JSON missing lidarr_queue_poll_interval_sec")
	}
}
