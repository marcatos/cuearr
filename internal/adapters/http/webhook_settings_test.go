package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestWebhookSecretIsWriteOnlyAndDeliveriesAreDiagnosed(t *testing.T) {
	const secret = "SENTINEL-webhook-hmac-secret-77aa"
	settings := &memSettingsStore{s: domain.Settings{MetricsEnabled: true, Auth: domain.AuthSettings{APIKey: testAPIKey}}}
	srv := httpapi.New(httpapi.Deps{
		Jobs:     &memJobStore{jobs: map[string]domain.Job{"j": {ID: "j", Status: domain.JobFailed, Error: "receiver echoed " + secret}}},
		Settings: settings, SessionSecret: []byte("test-session-secret"),
		WebhookDeliveries: func() map[string]map[string]int64 {
			return map[string]map[string]int64{"completed": {"ok": 3, "retried_ok": 1}, "failed": {"failed": 2}}
		},
		WebhookFailures: func() []ports.WebhookFailure {
			return []ports.WebhookFailure{{At: time.Unix(1_800_000_000, 0).UTC(), Event: "failed", JobID: "j", DeliveryID: "d1",
				Host: "hooks.example", StatusCode: 502, ErrorClass: "http_status", Attempts: 3}}
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		req.Header.Set("X-Api-Key", testAPIKey)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}
	put := `{"engine":"shntool","metrics_enabled":true,"webhook_url":"https://hooks.example/hook/path-token?k=v","webhook_secret":"` + secret + `"}`
	if code, body := call(http.MethodPut, "/api/v1/settings", put); code != http.StatusOK {
		t.Fatalf("put=%d %s", code, body)
	}
	if settings.s.WebhookSecret != secret {
		t.Fatal("secret not stored")
	}
	_, got := call(http.MethodGet, "/api/v1/settings", "")
	if strings.Contains(got, secret) || strings.Contains(got, `"webhook_secret":`) {
		t.Fatalf("settings GET echoed the webhook secret: %s", got)
	}
	if !strings.Contains(got, `"webhook_secret_set":true`) {
		t.Fatalf("webhook_secret_set missing: %s", got)
	}
	keep := `{"engine":"shntool","metrics_enabled":true,"webhook_url":"https://hooks.example/hook/path-token?k=v"}`
	if code, body := call(http.MethodPut, "/api/v1/settings", keep); code != http.StatusOK {
		t.Fatalf("keep put=%d %s", code, body)
	}
	if settings.s.WebhookSecret != secret {
		t.Fatal("blank webhook_secret cleared the stored value")
	}
	_, diag := call(http.MethodGet, "/api/v1/diagnostics", "")
	for _, leak := range []string{secret, "path-token", "k=v"} {
		if strings.Contains(diag, leak) {
			t.Fatalf("diagnostics leaked %q: %s", leak, diag)
		}
	}
	for _, want := range []string{`"webhook":{"enabled":true,"host":"hooks.example","signed":true`, `"status_code":502`, `"error_class":"http_status"`, `"attempts":3`} {
		if !strings.Contains(diag, want) {
			t.Fatalf("diagnostics missing %s: %s", want, diag)
		}
	}
	_, metrics := call(http.MethodGet, "/api/v1/metrics", "")
	for _, want := range []string{
		"# TYPE cuearr_webhook_deliveries_total counter",
		`cuearr_webhook_deliveries_total{event="completed",result="ok"} 3`,
		`cuearr_webhook_deliveries_total{event="completed",result="retried_ok"} 1`,
		`cuearr_webhook_deliveries_total{event="failed",result="failed"} 2`,
	} {
		if !strings.Contains(metrics, want) {
			t.Fatalf("metrics missing %s:\n%s", want, metrics)
		}
	}
}
