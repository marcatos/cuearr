package lidarr_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/lidarr"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestClientPing(t *testing.T) {
	const apiKey = "test-api-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q, want %q", r.Method, http.MethodGet)
		}
		if r.URL.Path != "/api/v1/system/status" {
			t.Errorf("path = %q, want %q", r.URL.Path, "/api/v1/system/status")
		}
		if got := r.Header.Get("X-Api-Key"); got != apiKey {
			t.Errorf("X-Api-Key = %q, want configured API key", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	client := lidarr.Client{
		BaseURL:    server.URL + "/",
		APIKey:     apiKey,
		HTTPClient: server.Client(),
	}

	if err := client.Ping(context.Background()); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
}

func TestClientRequestImportMapsPath(t *testing.T) {
	const apiKey = "test-api-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/command/7" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7,"status":"completed","result":"successful"}`))
			return
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want %q", r.Method, http.MethodPost)
		}
		if r.URL.Path != "/api/v1/command" {
			t.Errorf("path = %q, want %q", r.URL.Path, "/api/v1/command")
		}
		if got := r.Header.Get("X-Api-Key"); got != apiKey {
			t.Errorf("X-Api-Key = %q, want configured API key", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}

		var body struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if body.Name != "DownloadedAlbumsScan" {
			t.Errorf("name = %q, want DownloadedAlbumsScan", body.Name)
		}
		if body.Path != "/lidarr/music/album" {
			t.Errorf("path = %q, want %q", body.Path, "/lidarr/music/album")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":7,"status":"queued"}`))
	}))
	t.Cleanup(server.Close)

	client := lidarr.Client{
		BaseURL:      server.URL + "/",
		APIKey:       apiKey,
		HTTPClient:   server.Client(),
		PollInterval: time.Millisecond,
		PollTimeout:  time.Second,
		PathMap: []domain.PathMapRule{
			{From: "/downloads", To: "/lidarr"},
		},
	}

	if err := client.RequestImport(context.Background(), "/downloads/music/album"); err != nil {
		t.Fatalf("RequestImport() error = %v", err)
	}
}

func TestClientRequestImportFailsWhenCommandIsUnsuccessful(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":9,"status":"queued"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":9,"status":"completed","result":"unsuccessful","message":"Failed to import"}`))
	}))
	t.Cleanup(server.Close)
	client := lidarr.Client{
		BaseURL: server.URL, APIKey: "k", HTTPClient: server.Client(),
		PollInterval: time.Millisecond, PollTimeout: time.Second,
	}
	err := client.RequestImport(context.Background(), "/out/album")
	if err == nil || !strings.Contains(err.Error(), "Failed to import") {
		t.Fatalf("error=%v, want Failed to import", err)
	}
}

func TestAwaitImportReportsMissingCommand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	client := lidarr.Client{
		BaseURL: server.URL, APIKey: "k", HTTPClient: server.Client(),
		PollInterval: time.Millisecond, PollTimeout: time.Second,
	}
	err := client.AwaitImport(context.Background(), 77, time.Second)
	if !errors.Is(err, ports.ErrLidarrCommandGone) {
		t.Fatalf("error=%v", err)
	}
}

func TestClientRequestImportTimesOutWhileCommandRuns(t *testing.T) {
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":4,"status":"started"}`))
			return
		}
		polls.Add(1)
		_, _ = w.Write([]byte(`{"id":4,"status":"started"}`))
	}))
	t.Cleanup(server.Close)
	client := lidarr.Client{
		BaseURL: server.URL, APIKey: "k", HTTPClient: server.Client(),
		PollInterval: 5 * time.Millisecond, PollTimeout: 30 * time.Millisecond,
	}
	err := client.RequestImport(context.Background(), "/out/album")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("error=%v, want timeout", err)
	}
	if polls.Load() == 0 {
		t.Fatal("expected at least one command poll")
	}
}

func TestClientReturnsSanitizedErrorForUnauthorizedResponse(t *testing.T) {
	const apiKey = "secret-api-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "authentication failed", http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	client := lidarr.Client{
		BaseURL:    server.URL,
		APIKey:     apiKey,
		HTTPClient: server.Client(),
	}

	err := client.Ping(context.Background())
	if err == nil {
		t.Fatal("Ping() error = nil, want unauthorized response error")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("Ping() error = %q, want status and body snippet", err)
	}
	if strings.Contains(err.Error(), apiKey) {
		t.Fatalf("Ping() error exposed API key: %q", err)
	}
}
