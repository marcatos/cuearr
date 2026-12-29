package httpapi_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/domain"
)

func TestSidecarSettingDefaultsOffAndRoundTrips(t *testing.T) {
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey}}}
	srv := httpapi.New(httpapi.Deps{Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret")})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	call := func(method, body string) (int, string) {
		req, _ := http.NewRequest(method, ts.URL+"/api/v1/settings", strings.NewReader(body))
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
	if _, got := call(http.MethodGet, ""); !strings.Contains(got, `"copy_sidecar_assets":false`) || !strings.Contains(got, `"copy_artwork_dirs":false`) {
		t.Fatalf("default GET: %s", got)
	}
	if code, body := call(http.MethodPut, `{"engine":"shntool","copy_sidecar_assets":true,"copy_artwork_dirs":true}`); code != http.StatusOK {
		t.Fatalf("put=%d %s", code, body)
	}
	if !settings.s.CopySidecarAssets || !settings.s.CopyArtworkDirs {
		t.Fatal("copy_sidecar_assets not stored")
	}
	if _, got := call(http.MethodGet, ""); !strings.Contains(got, `"copy_sidecar_assets":true`) || !strings.Contains(got, `"copy_artwork_dirs":true`) {
		t.Fatalf("GET after enable: %s", got)
	}
	if code, _ := call(http.MethodPut, `{"engine":"shntool"}`); code != http.StatusOK || settings.s.CopySidecarAssets || settings.s.CopyArtworkDirs {
		t.Fatal("omitting the field must turn the copy off")
	}
}
