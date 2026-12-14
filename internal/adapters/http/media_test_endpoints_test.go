package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/marcatos/cuearr/internal/adapters/http"
	"github.com/marcatos/cuearr/internal/adapters/notify"
	"github.com/marcatos/cuearr/internal/domain"
)

type testResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Error   string `json:"error"`
}

func postTest(t *testing.T, ts *httptest.Server, path string, withKey bool) (int, testResult, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+path, nil)
	if withKey {
		req.Header.Set("X-Api-Key", testAPIKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out testResult
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

func TestJellyfinTestEndpointAgainstFakeServer(t *testing.T) {
	const key = "jf-endpoint-key"
	jellyfin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/System/Info" || r.Header.Get("Authorization") != "MediaBrowser Token=\""+key+"\"" || r.Header.Get("X-Emby-Token") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.10.3"}`))
	}))
	defer jellyfin.Close()
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey}, JellyfinURL: jellyfin.URL, JellyfinAPIKey: key}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret"),
		TestJellyfin: func(ctx context.Context, url, apiKey string) (string, error) {
			return notify.Jellyfin{Client: jellyfin.Client()}.Ping(ctx, url, apiKey)
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	if code, _, _ := postTest(t, ts, "/api/v1/jellyfin/test", false); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated test=%d", code)
	}
	code, got, raw := postTest(t, ts, "/api/v1/jellyfin/test", true)
	if code != http.StatusOK || !got.OK || !strings.Contains(got.Message, "den 10.10.3") {
		t.Fatalf("ok test=%d %s", code, raw)
	}
	settings.s.JellyfinAPIKey = "jf-wrong-key"
	code, got, raw = postTest(t, ts, "/api/v1/jellyfin/test", true)
	if code != http.StatusOK || got.OK || !strings.Contains(got.Error, "HTTP 401") {
		t.Fatalf("bad key test=%d %s", code, raw)
	}
	if strings.Contains(raw, "jf-wrong-key") {
		t.Fatal("response leaked the API key")
	}
	settings.s.JellyfinAPIKey = ""
	_, got, _ = postTest(t, ts, "/api/v1/jellyfin/test", true)
	if got.OK || !strings.Contains(got.Error, "Set the Jellyfin URL and API key") {
		t.Fatalf("missing key result=%+v", got)
	}
}

func TestNavidromeTestEndpointAgainstFakeServer(t *testing.T) {
	navidrome := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/ping" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("u") != "admin" {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong username or password"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	}))
	defer navidrome.Close()
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey},
		NavidromeURL: navidrome.URL, NavidromeUsername: "admin", NavidromePassword: "nd-endpoint-pass"}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret"),
		TestNavidrome: func(ctx context.Context, url, username, password string) error {
			return notify.Navidrome{Client: navidrome.Client()}.Ping(ctx, url, username, password)
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	code, got, raw := postTest(t, ts, "/api/v1/navidrome/test", true)
	if code != http.StatusOK || !got.OK || got.Message != "Navidrome accepted the credentials." {
		t.Fatalf("ok test=%d %s", code, raw)
	}
	settings.s.NavidromeUsername = "intruder"
	_, got, raw = postTest(t, ts, "/api/v1/navidrome/test", true)
	if got.OK || !strings.Contains(got.Error, "subsonic error 40") {
		t.Fatalf("bad credentials result=%s", raw)
	}
	if strings.Contains(raw, "nd-endpoint-pass") || strings.Contains(raw, "intruder") {
		t.Fatal("response leaked a credential")
	}
	settings.s.NavidromePassword = ""
	_, got, _ = postTest(t, ts, "/api/v1/navidrome/test", true)
	if got.OK || !strings.Contains(got.Error, "Set the Navidrome URL, username and password") {
		t.Fatalf("missing password result=%+v", got)
	}
}

func TestMediaTestEndpointsUnconfigured(t *testing.T) {
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey}}}
	srv := httpapi.New(httpapi.Deps{Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret")})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for _, path := range []string{"/api/v1/jellyfin/test", "/api/v1/navidrome/test"} {
		if code, _, _ := postTest(t, ts, path, true); code != http.StatusNotImplemented {
			t.Fatalf("%s=%d", path, code)
		}
	}
}

func TestMediaTestEndpointsSurfaceTransportErrors(t *testing.T) {
	settings := &memSettingsStore{s: domain.Settings{Auth: domain.AuthSettings{APIKey: testAPIKey},
		JellyfinURL: "http://jellyfin:8096", JellyfinAPIKey: "k", NavidromeURL: "http://navidrome:4533", NavidromeUsername: "u", NavidromePassword: "p"}}
	srv := httpapi.New(httpapi.Deps{
		Jobs: &memJobStore{jobs: map[string]domain.Job{}}, Settings: settings, SessionSecret: []byte("test-session-secret"),
		TestJellyfin: func(context.Context, string, string) (string, error) {
			return "", errors.New("jellyfin request failed: connection refused")
		},
		TestNavidrome: func(context.Context, string, string, string) error {
			return errors.New("navidrome request failed: no such host")
		},
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	if _, got, _ := postTest(t, ts, "/api/v1/jellyfin/test", true); got.OK || got.Error != "jellyfin request failed: connection refused" {
		t.Fatalf("jellyfin=%+v", got)
	}
	if _, got, _ := postTest(t, ts, "/api/v1/navidrome/test", true); got.OK || got.Error != "navidrome request failed: no such host" {
		t.Fatalf("navidrome=%+v", got)
	}
}
