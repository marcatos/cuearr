package notify

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fastRetry(t *testing.T) {
	t.Helper()
	old := refreshBackoff
	refreshBackoff = time.Millisecond
	t.Cleanup(func() { refreshBackoff = old })
}

func captureLog() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func TestJellyfinMediaUpdatedSendsPathAndToken(t *testing.T) {
	const key = "jf-key-0001"
	var got struct {
		Updates []struct{ Path, UpdateType string }
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/jf/Library/Media/Updated" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "MediaBrowser Token=\""+key+"\"" || r.Header.Get("X-Emby-Token") != "" {
			t.Errorf("missing token header")
		}
		if r.URL.RawQuery != "" {
			t.Errorf("token must not be in the query: %q", r.URL.RawQuery)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	log, buf := captureLog()
	if err := (Jellyfin{Client: srv.Client(), Log: log}).RefreshPath(context.Background(), srv.URL+"/jf/", key, "/music/A/B (2001)"); err != nil {
		t.Fatal(err)
	}
	if len(got.Updates) != 1 || got.Updates[0].Path != "/music/A/B (2001)" || got.Updates[0].UpdateType != "Created" {
		t.Fatalf("payload=%+v", got)
	}
	if strings.Contains(buf.String(), key) {
		t.Fatal("log leaked the Jellyfin API key")
	}
}

func TestJellyfinFallsBackToLibraryRefresh(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/Library/Media/Updated" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := (Jellyfin{Client: srv.Client()}).RefreshPath(context.Background(), srv.URL, "k", "/music/A"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(paths, ",") != "/Library/Media/Updated,/Library/Refresh" {
		t.Fatalf("paths=%v", paths)
	}
}

func TestJellyfinEmptyPathRequestsLibraryRefreshOnly(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "MediaBrowser Token=\""+key+"\"" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := (Jellyfin{Client: srv.Client()}).RefreshPath(context.Background(), srv.URL, key, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Join(paths, ",") != "POST /Library/Refresh" {
		t.Fatalf("paths=%v", paths)
	}
}

// Jellyfin 12.4+ defaults to EnableLegacyAuthorization=false and answers 401
// to X-Emby-Token. Simulate that server: only the Authorization header works.
func TestJellyfinWorksWithLegacyAuthorizationDisabled(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "" || r.Header.Get("Authorization") != "MediaBrowser Token=\""+key+"\"" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/System/Info" {
			_, _ = w.Write([]byte(`{"ServerName":"jf","Version":"12.4.0"}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	jf := Jellyfin{Client: srv.Client()}
	if info, err := jf.Ping(context.Background(), srv.URL, key); err != nil || info != "jf 12.4.0" {
		t.Fatalf("ping info=%q err=%v", info, err)
	}
	if err := jf.RefreshPath(context.Background(), srv.URL, key, "/music/A"); err != nil {
		t.Fatal(err)
	}
}

func TestJellyfinRejectsKeyThatBreaksTheHeader(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	const bad = "abc\", Other=\"x"
	jf := Jellyfin{Client: srv.Client()}
	if err := jf.RefreshPath(context.Background(), srv.URL, bad, "/music/A"); err == nil || strings.Contains(err.Error(), bad) {
		t.Fatalf("refresh err=%v", err)
	}
	if _, err := jf.Ping(context.Background(), srv.URL, bad); err == nil || strings.Contains(err.Error(), bad) {
		t.Fatalf("ping err=%v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestJellyfinAuthFailureIsNotRetried(t *testing.T) {
	fastRetry(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	err := (Jellyfin{Client: srv.Client()}).RefreshPath(context.Background(), srv.URL, "bad-key", "/music/A")
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "bad-key") {
		t.Fatalf("err=%v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestJellyfin5xxRetriesThenSucceeds(t *testing.T) {
	fastRetry(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := (Jellyfin{Client: srv.Client()}).RefreshPath(context.Background(), srv.URL, "k", "/music/A"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestJellyfin5xxGivesUpAfterThreeAttempts(t *testing.T) {
	fastRetry(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	if err := (Jellyfin{Client: srv.Client()}).RefreshPath(context.Background(), srv.URL, "k", "/music/A"); err == nil {
		t.Fatal("want error")
	}
	if calls.Load() != 3 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestNavidromeStartScanTokenAuth(t *testing.T) {
	const password = "nd-password-xyz"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/startScan" {
			t.Errorf("path=%s", r.URL.Path)
		}
		q := r.URL.Query()
		sum := md5.Sum([]byte(password + "abc123"))
		if q.Get("u") != "admin" || q.Get("s") != "abc123" || q.Get("t") != hex.EncodeToString(sum[:]) ||
			q.Get("v") != "1.16.1" || q.Get("c") != "cuearr" || q.Get("f") != "json" || q.Has("p") {
			t.Errorf("query=%s", r.URL.RawQuery)
		}
		if strings.Contains(r.URL.RawQuery, password) {
			t.Error("password sent in clear")
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","scanStatus":{"scanning":true}}}`))
	}))
	defer srv.Close()
	log, buf := captureLog()
	nd := Navidrome{Client: srv.Client(), Log: log, Salt: func() string { return "abc123" }}
	if err := nd.StartScan(context.Background(), srv.URL, "admin", password); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), password) {
		t.Fatal("log leaked password")
	}
}

func TestNavidromeAuthFailureAndRedaction(t *testing.T) {
	fastRetry(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong username or password"}}}`))
	}))
	defer srv.Close()
	err := (Navidrome{Client: srv.Client()}).StartScan(context.Background(), srv.URL, "admin", "secret-pass")
	if err == nil || !strings.Contains(err.Error(), "subsonic error 40") {
		t.Fatalf("err=%v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("auth failure retried: calls=%d", calls.Load())
	}
}

func TestNavidromeTransportErrorDoesNotLeakToken(t *testing.T) {
	fastRetry(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	err := (Navidrome{Salt: func() string { return "saltsalt" }}).StartScan(context.Background(), url, "admin", "secret-pass")
	if err == nil {
		t.Fatal("want error")
	}
	sum := md5.Sum([]byte("secret-pass" + "saltsalt"))
	if strings.Contains(err.Error(), hex.EncodeToString(sum[:])) || strings.Contains(err.Error(), "startScan?") {
		t.Fatalf("error leaks the request URL: %v", err)
	}
}

func TestNavidrome5xxRetry(t *testing.T) {
	fastRetry(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	}))
	defer srv.Close()
	if err := (Navidrome{Client: srv.Client()}).StartScan(context.Background(), srv.URL, "u", "p"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestValidateServerURL(t *testing.T) {
	for _, ok := range []string{"http://jellyfin:8096", "https://music.example.org/navidrome"} {
		if err := ValidateServerURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "jellyfin:8096", "ftp://x", "file:///etc/passwd", "http://user:pw@host", "http://host/?api_key=x", "http:///nohost"} {
		if err := ValidateServerURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
