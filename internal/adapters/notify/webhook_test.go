package notify_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/notify"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestWebhookRetriesThenDelivers(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		var notice ports.JobNotice
		if err := json.Unmarshal(body, &notice); err != nil {
			t.Errorf("decode: %v", err)
		}
		if notice.Event != "failed" || notice.JobID != "job-1" {
			t.Errorf("notice=%+v", notice)
		}
		if n < 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	_, err := (notify.Webhook{Client: server.Client(), Attempts: 3, Backoff: time.Millisecond}).Notify(
		context.Background(), server.URL, "", ports.JobNotice{Event: "failed", JobID: "job-1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits=%d", hits.Load())
	}
}

func TestWebhookDoesNotRetryClientError(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	_, err := (notify.Webhook{Client: server.Client(), Attempts: 3, Backoff: time.Millisecond}).Notify(
		context.Background(), server.URL, "", ports.JobNotice{Event: "failed", JobID: "job-1"},
	)
	if err == nil || hits.Load() != 1 {
		t.Fatalf("err=%v hits=%d", err, hits.Load())
	}
}

func TestPlexRefreshUsesHeaderAndPath(t *testing.T) {
	var gotPath, gotToken, gotSection string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Plex-Token")
		gotPath = r.URL.Query().Get("path")
		gotSection = r.URL.Path
		if r.URL.Query().Get("X-Plex-Token") != "" {
			t.Error("token leaked into the query")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	err := (notify.Plex{Client: server.Client()}).RefreshPath(context.Background(), server.URL, "secret-token", "2", "/data/music/Album")
	if err != nil {
		t.Fatal(err)
	}
	if gotToken != "secret-token" || gotPath != "/data/music/Album" || gotSection != "/library/sections/2/refresh" {
		t.Fatalf("token set=%v path=%s section=%s", gotToken != "", gotPath, gotSection)
	}
}

func TestPlexRefreshEmptyPathRequestsWholeSection(t *testing.T) {
	var gotURI, gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURI = r.URL.RequestURI()
		gotToken = r.Header.Get("X-Plex-Token")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	err := (notify.Plex{Client: server.Client()}).RefreshPath(context.Background(), server.URL, "secret-token", "2", "")
	if err != nil {
		t.Fatal(err)
	}
	if gotURI != "/library/sections/2/refresh" || gotToken != "secret-token" {
		t.Fatalf("uri=%q token set=%v (no path query expected)", gotURI, gotToken != "")
	}
}
