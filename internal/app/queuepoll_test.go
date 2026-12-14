package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/marcatos/cuearr/internal/adapters/lidarr"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

const queueTestAPIKey = "queue-secret-key-123"

type fakeQueueRecord struct {
	ID                   int    `json:"id"`
	Title                string `json:"title"`
	TrackedDownloadState string `json:"trackedDownloadState"`
	OutputPath           string `json:"outputPath"`
}

// fakeLidarrQueue serves /api/v1/queue in pages of two so pagination is exercised.
func fakeLidarrQueue(t *testing.T, records []fakeQueueRecord, fail *atomic.Bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/queue" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Api-Key") != queueTestAPIKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if fail != nil && fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("boom apikey=" + queueTestAPIKey))
			return
		}
		if r.URL.Query().Get("includeUnknownArtistItems") != "true" {
			t.Errorf("includeUnknownArtistItems missing: %s", r.URL.RawQuery)
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		start := (page - 1) * 2
		end := min(start+2, len(records))
		if start > len(records) {
			start = len(records)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"page": page, "pageSize": 2, "totalRecords": len(records),
			"records": records[start:end],
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func writeQueueAlbum(t *testing.T, dir string, withCue bool) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "image.flac"), []byte("fLaC-fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if withCue {
		cue := "PERFORMER \"A\"\nTITLE \"B\"\nFILE \"image.flac\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 01:00:00\n"
		if err := os.WriteFile(filepath.Join(dir, "image.cue"), []byte(cue), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func listEntries(path string) ([]domain.DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]domain.DirEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, domain.DirEntry{Name: e.Name()})
	}
	return out, nil
}

func TestQueuePollerEnqueuesBlockedCueOnceAndSkipsOthers(t *testing.T) {
	root := t.TempDir()
	local := filepath.Join(root, "downloads")
	blocked := filepath.Join(local, "Artist - Blocked")
	pending := filepath.Join(local, "Artist - Pending")
	perTrack := filepath.Join(local, "Artist - PerTrack")
	ready := filepath.Join(local, "Artist - Importable")
	writeQueueAlbum(t, blocked, true)
	writeQueueAlbum(t, pending, true)
	writeQueueAlbum(t, perTrack, false)
	writeQueueAlbum(t, ready, true)

	records := []fakeQueueRecord{
		{ID: 1, TrackedDownloadState: "importBlocked", OutputPath: "/lidarr/downloads/Artist - Blocked"},
		{ID: 2, TrackedDownloadState: "importPending", OutputPath: "/lidarr/downloads/Artist - Pending/image.flac"},
		{ID: 3, TrackedDownloadState: "importBlocked", OutputPath: "/lidarr/downloads/Artist - PerTrack"},
		{ID: 4, TrackedDownloadState: "imported", OutputPath: "/lidarr/downloads/Artist - Importable"},
		{ID: 5, TrackedDownloadState: "importBlocked", OutputPath: "/elsewhere/not-mounted"},
		{ID: 6, TrackedDownloadState: "importBlocked", OutputPath: ""},
		{ID: 7, TrackedDownloadState: "downloading", OutputPath: "/lidarr/downloads/Artist - Blocked"},
	}
	srv := fakeLidarrQueue(t, records, nil)
	store := &fakeJobStore{}
	var enqueueCalls atomic.Int32
	poller := &app.QueuePoller{
		Reader: lidarr.Client{BaseURL: srv.URL, APIKey: queueTestAPIKey, HTTPClient: srv.Client()},
		Enqueue: func(ctx context.Context, dir string) (domain.Job, bool, error) {
			enqueueCalls.Add(1)
			return app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries)
		},
	}
	settings := domain.Settings{
		LidarrURL: srv.URL, LidarrAPIKey: queueTestAPIKey, LidarrQueuePollIntervalSec: 60,
		LidarrPathMap: []domain.PathMapRule{{From: local, To: "/lidarr/downloads"}},
	}

	first, err := poller.PollOnce(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	if first.Items != 7 || first.Enqueued != 2 {
		t.Fatalf("first poll = %+v", first)
	}
	want := map[string]int{
		app.QueueSkipNotCue: 1, app.QueueSkipNotStuck: 2, app.QueueSkipUnmapped: 1, app.QueueSkipNoOutputPath: 1,
	}
	for reason, n := range want {
		if first.Skipped[reason] != n {
			t.Fatalf("skipped[%s]=%d want %d (%v)", reason, first.Skipped[reason], n, first.Skipped)
		}
	}
	jobs, _ := store.List(context.Background(), 100)
	if len(jobs) != 2 {
		t.Fatalf("jobs=%d", len(jobs))
	}
	for _, job := range jobs {
		if !strings.HasPrefix(job.CuePath, local) {
			t.Fatalf("job cue path %q is not the local mapped path", job.CuePath)
		}
	}

	callsAfterFirst := enqueueCalls.Load()
	second, err := poller.PollOnce(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	if second.Enqueued != 0 || second.Skipped[app.QueueSkipAlreadyEnqueued] != 2 {
		t.Fatalf("second poll = %+v", second)
	}
	if got := enqueueCalls.Load() - callsAfterFirst; got != 1 {
		t.Fatalf("second poll re-scanned %d dirs, want only the non-CUE one", got)
	}
	jobs, _ = store.List(context.Background(), 100)
	if len(jobs) != 2 {
		t.Fatalf("jobs after repeat poll=%d", len(jobs))
	}

	status := poller.Status()
	if status.Polls != 2 || status.Enqueued != 2 || !status.Enabled || status.IntervalSec != 60 {
		t.Fatalf("status=%+v", status)
	}
}

func TestQueuePollerRestartDedupsThroughFingerprint(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Artist - Album")
	writeQueueAlbum(t, album, true)
	srv := fakeLidarrQueue(t, []fakeQueueRecord{{ID: 1, TrackedDownloadState: "importBlocked", OutputPath: album}}, nil)
	store := &fakeJobStore{}
	settings := domain.Settings{LidarrURL: srv.URL, LidarrAPIKey: queueTestAPIKey}
	for i := 0; i < 2; i++ {
		// A fresh poller has no in-memory cache, like a process restart.
		poller := &app.QueuePoller{
			Reader: lidarr.Client{BaseURL: srv.URL, APIKey: queueTestAPIKey, HTTPClient: srv.Client()},
			Enqueue: func(ctx context.Context, dir string) (domain.Job, bool, error) {
				return app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries)
			},
		}
		result, err := poller.PollOnce(context.Background(), settings)
		if err != nil {
			t.Fatal(err)
		}
		wantEnqueued := 1
		if i == 1 {
			wantEnqueued = 0
		}
		if result.Enqueued != wantEnqueued {
			t.Fatalf("poll %d enqueued=%d", i, result.Enqueued)
		}
	}
	jobs, _ := store.List(context.Background(), 10)
	if len(jobs) != 1 {
		t.Fatalf("jobs=%d", len(jobs))
	}
}

func TestQueuePollerLidarrDownIsCountedAndRedacted(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	root := t.TempDir()
	album := filepath.Join(root, "Album")
	writeQueueAlbum(t, album, true)
	srv := fakeLidarrQueue(t, []fakeQueueRecord{{ID: 1, TrackedDownloadState: "importBlocked", OutputPath: album}}, &fail)
	store := &fakeJobStore{}
	poller := &app.QueuePoller{
		Reader: lidarr.Client{BaseURL: srv.URL, APIKey: queueTestAPIKey, HTTPClient: srv.Client()},
		Enqueue: func(ctx context.Context, dir string) (domain.Job, bool, error) {
			return app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries)
		},
	}
	settings := domain.Settings{LidarrURL: srv.URL, LidarrAPIKey: queueTestAPIKey}
	if _, err := poller.PollOnce(context.Background(), settings); err == nil {
		t.Fatal("want error while Lidarr is down")
	}
	status := poller.Status()
	if status.Errors != 1 || status.LastError == "" || strings.Contains(status.LastError, queueTestAPIKey) {
		t.Fatalf("status=%+v", status)
	}
	// Lidarr recovers: the same poller keeps working.
	fail.Store(false)
	result, err := poller.PollOnce(context.Background(), settings)
	if err != nil || result.Enqueued != 1 {
		t.Fatalf("after recovery result=%+v err=%v", result, err)
	}
	if status := poller.Status(); status.LastError != "" || status.Polls != 2 {
		t.Fatalf("status after recovery=%+v", status)
	}
}

func TestQueuePollerTransportErrorAndCancellation(t *testing.T) {
	poller := &app.QueuePoller{
		Reader: lidarr.Client{BaseURL: "http://127.0.0.1:1", APIKey: queueTestAPIKey},
		Enqueue: func(context.Context, string) (domain.Job, bool, error) {
			return domain.Job{}, false, errors.New("must not be called")
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := poller.PollOnce(ctx, domain.Settings{LidarrAPIKey: queueTestAPIKey}); err == nil {
		t.Fatal("want error")
	}
	if poller.Status().Errors != 1 {
		t.Fatalf("status=%+v", poller.Status())
	}
}
