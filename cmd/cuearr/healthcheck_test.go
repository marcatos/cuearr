package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHealthURL(t *testing.T) {
	for addr, want := range map[string]string{
		"":               "http://127.0.0.1:8787/api/v1/health",
		":8787":          "http://127.0.0.1:8787/api/v1/health",
		"0.0.0.0:9000":   "http://127.0.0.1:9000/api/v1/health",
		"[::]:9000":      "http://127.0.0.1:9000/api/v1/health",
		"10.0.0.5:8787":  "http://10.0.0.5:8787/api/v1/health",
		"localhost:1234": "http://localhost:1234/api/v1/health",
	} {
		if got := healthURL(addr); got != want {
			t.Errorf("healthURL(%q)=%q want %q", addr, got, want)
		}
	}
}

func TestHealthcheck(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"healthy", 200, `{"ok":true,"sqlite_ok":true}`, ""},
		{"sqlite down", 503, `{"ok":false,"sqlite_ok":false}`, "status 503"},
		{"ok false", 200, `{"ok":false}`, "ok=false"},
		{"not json", 200, `<html>`, "decode"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/health" {
					http.NotFound(w, r)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			err := runHealthcheck([]string{"--url", srv.URL + "/api/v1/health"}, srv.Client())
			if tc.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("err=%v want %q", err, tc.wantErr)
			}
		})
	}
}

func TestHealthcheckReadsAddressFromConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	cfg := filepath.Join(t.TempDir(), "cuearr.yaml")
	if err := os.WriteFile(cfg, []byte("http_addr: \""+addr+"\"\ndata_dir: /tmp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runHealthcheck([]string{"--config", cfg}, srv.Client()); err != nil {
		t.Fatal(err)
	}
}

func TestHealthcheckFailsWhenNothingListens(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL + "/api/v1/health"
	srv.Close()
	if err := runHealthcheck([]string{"--url", url, "--timeout", "1s"}, nil); err == nil {
		t.Fatal("expected connection error")
	}
}
