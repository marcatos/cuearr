package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/domain"
)

func TestMetricsHiddenUntilEnabledAndAuthed(t *testing.T) {
	settings := &memSettingsStore{s: domain.Settings{
		Auth: domain.AuthSettings{APIKey: testAPIKey},
	}}
	jobs := &memJobStore{jobs: map[string]domain.Job{
		"done": {
			ID: "done", Status: domain.JobCompleted, ImportStatus: domain.ImportImported,
			StartedAt:  time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC),
			FinishedAt: time.Date(2026, 12, 11, 3, 0, 10, 0, time.UTC),
		},
		"bad": {ID: "bad", Status: domain.JobFailed, ImportStatus: domain.ImportFailed},
	}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: jobs, Settings: settings, SessionSecret: []byte("test-session-secret"),
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	open, err := http.Get(ts.URL + "/api/v1/metrics")
	if err != nil {
		t.Fatal(err)
	}
	open.Body.Close()
	if open.StatusCode != http.StatusUnauthorized {
		t.Fatalf("open status=%d", open.StatusCode)
	}
	closed, err := apiGet(ts.URL + "/api/v1/metrics")
	if err != nil {
		t.Fatal(err)
	}
	closed.Body.Close()
	if closed.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled status=%d", closed.StatusCode)
	}
	settings.s.MetricsEnabled = true
	res, err := apiGet(ts.URL + "/api/v1/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%s", res.StatusCode, body)
	}
	text := string(body)
	for _, needle := range []string{
		`cuearr_jobs{status="completed"} 1`,
		`cuearr_jobs{status="failed"} 1`,
		`cuearr_import_outcomes{status="imported"} 1`,
		`cuearr_import_outcomes{status="failed"} 1`,
		"cuearr_split_duration_seconds_count 1",
		"cuearr_split_duration_seconds_sum 10",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("missing %s in %s", needle, text)
		}
	}
	_ = context.Background()
}
