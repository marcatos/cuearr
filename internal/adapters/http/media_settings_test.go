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

func TestMediaServerSettingsSecretsAndValidation(t *testing.T) {
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey}}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{
			"j": {ID: "j", Status: domain.JobFailed, Error: "jellyfin said jf-secret-1 navidrome nd-secret-2"},
		}},
		Settings: settings, SessionSecret: []byte("test-session-secret"),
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
	put := `{"engine":"shntool","jellyfin_refresh_enabled":true,"jellyfin_url":"http://jellyfin:8096","jellyfin_api_key":"jf-secret-1",
		"jellyfin_path_from":"/out","jellyfin_path_to":"/music","navidrome_refresh_enabled":true,"navidrome_url":"http://navidrome:4533",
		"navidrome_username":"admin","navidrome_password":"nd-secret-2"}`
	if code, body := call(http.MethodPut, "/api/v1/settings", put); code != http.StatusOK {
		t.Fatalf("put=%d %s", code, body)
	}
	if settings.s.JellyfinAPIKey != "jf-secret-1" || settings.s.NavidromePassword != "nd-secret-2" || settings.s.JellyfinPathTo != "/music" {
		t.Fatalf("stored=%+v", settings.s)
	}
	_, got := call(http.MethodGet, "/api/v1/settings", "")
	if strings.Contains(got, "jf-secret-1") || strings.Contains(got, "nd-secret-2") {
		t.Fatal("settings GET leaked a media-server secret")
	}
	for _, want := range []string{`"jellyfin_api_key_set":true`, `"navidrome_password_set":true`, `"navidrome_username":"admin"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("settings missing %s: %s", want, got)
		}
	}
	// Blank secrets keep the stored values.
	keep := `{"engine":"shntool","jellyfin_refresh_enabled":true,"jellyfin_url":"http://jellyfin:8096","navidrome_url":"http://navidrome:4533","navidrome_username":"admin"}`
	if code, body := call(http.MethodPut, "/api/v1/settings", keep); code != http.StatusOK {
		t.Fatalf("keep put=%d %s", code, body)
	}
	if settings.s.JellyfinAPIKey != "jf-secret-1" || settings.s.NavidromePassword != "nd-secret-2" {
		t.Fatal("blank secret cleared the stored value")
	}
	for _, bad := range []string{
		`{"engine":"shntool","jellyfin_url":"file:///etc/passwd"}`,
		`{"engine":"shntool","navidrome_url":"http://user:pw@navidrome"}`,
		`{"engine":"shntool","jellyfin_url":"jellyfin:8096"}`,
	} {
		if code, body := call(http.MethodPut, "/api/v1/settings", bad); code != http.StatusBadRequest {
			t.Fatalf("%s accepted with %d", bad, code)
		} else if !strings.Contains(body, "_url") {
			t.Fatalf("error does not name the field: %s", body)
		}
	}
	_, diag := call(http.MethodGet, "/api/v1/diagnostics", "")
	if strings.Contains(diag, "jf-secret-1") || strings.Contains(diag, "nd-secret-2") {
		t.Fatalf("diagnostics leaked a media-server secret: %s", diag)
	}
	if !strings.Contains(diag, `"jellyfin":{"enabled":true,"host":"jellyfin:8096"}`) {
		t.Fatalf("diagnostics media servers: %s", diag)
	}
}
