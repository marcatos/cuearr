package notify

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestJellyfinPingSendsTokenAndReturnsServerInfo(t *testing.T) {
	const key = "jf-ping-key-0001"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/jf/System/Info" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "MediaBrowser Token=\""+key+"\"" || r.Header.Get("X-Emby-Token") != "" || r.URL.RawQuery != "" {
			t.Errorf("authorization set=%v query=%q", r.Header.Get("Authorization") != "", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.10.3","Id":"x"}`))
	}))
	defer srv.Close()
	got, err := (Jellyfin{Client: srv.Client()}).Ping(context.Background(), srv.URL+"/jf/", key)
	if err != nil {
		t.Fatal(err)
	}
	if got != "den 10.10.3" {
		t.Fatalf("server info=%q", got)
	}
}

func TestJellyfinPingAuthFailureIsSingleAttemptAndRedacted(t *testing.T) {
	const key = "jf-ping-key-bad"
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := (Jellyfin{Client: srv.Client()}).Ping(context.Background(), srv.URL, key)
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), key) {
		t.Fatal("error leaked the API key")
	}
	if calls.Load() != 1 {
		t.Fatalf("ping must not retry, calls=%d", calls.Load())
	}
}

func TestJellyfinPingRejectsBadInputAndNonJSON(t *testing.T) {
	ctx := context.Background()
	if _, err := (Jellyfin{}).Ping(ctx, "jellyfin:8096", "k"); err == nil || !strings.Contains(err.Error(), "jellyfin url") {
		t.Fatalf("bad url err=%v", err)
	}
	if _, err := (Jellyfin{}).Ping(ctx, "http://jellyfin:8096", " "); err == nil || !strings.Contains(err.Error(), "api key") {
		t.Fatalf("missing key err=%v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>not jellyfin</html>"))
	}))
	defer srv.Close()
	if _, err := (Jellyfin{Client: srv.Client()}).Ping(ctx, srv.URL, "k"); err == nil || !strings.Contains(err.Error(), "not Jellyfin") {
		t.Fatalf("non-JSON err=%v", err)
	}
}

func TestNavidromePingUsesTokenSaltAuth(t *testing.T) {
	const password = "nd-ping-pass"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/nd/rest/ping" {
			t.Errorf("path=%s", r.URL.Path)
		}
		q := r.URL.Query()
		sum := md5.Sum([]byte(password + q.Get("s")))
		if q.Get("u") != "admin" || q.Get("t") != hex.EncodeToString(sum[:]) || q.Get("s") != "fixedsalt" || q.Get("p") != "" {
			t.Errorf("bad auth query: u=%q s=%q p-set=%v", q.Get("u"), q.Get("s"), q.Get("p") != "")
		}
		if q.Get("v") != SubsonicAPIVersion || q.Get("c") != "cuearr" || q.Get("f") != "json" {
			t.Errorf("bad protocol query")
		}
		if strings.Contains(r.URL.RawQuery, password) {
			t.Errorf("clear password in query")
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1"}}`))
	}))
	defer srv.Close()
	n := Navidrome{Client: srv.Client(), Salt: func() string { return "fixedsalt" }}
	if err := n.Ping(context.Background(), srv.URL+"/nd", "admin", password); err != nil {
		t.Fatal(err)
	}
}

func TestNavidromePingReportsSubsonicAuthError(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong username or password for admin"}}}`))
	}))
	defer srv.Close()
	err := (Navidrome{Client: srv.Client()}).Ping(context.Background(), srv.URL, "admin", "wrong-pass")
	if err == nil || !strings.Contains(err.Error(), "navidrome ping failed: subsonic error 40") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "admin") || strings.Contains(err.Error(), "wrong-pass") {
		t.Fatalf("error leaked credentials: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("ping must not retry, calls=%d", calls.Load())
	}
	if err := (Navidrome{}).Ping(context.Background(), "http://navidrome:4533", "", "x"); err == nil {
		t.Fatal("missing username accepted")
	}
}
