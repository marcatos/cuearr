package app_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

// writeDiscGroupManifest writes a grouped album folder's publication manifest:
// discs maps a disc number to the job that published it.
func writeDiscGroupManifest(t *testing.T, dir string, total int, discs map[int]string) {
	t.Helper()
	type disc struct {
		Disc  int      `json:"disc"`
		JobID string   `json:"job_id"`
		Files []string `json:"files"`
	}
	manifest := struct {
		JobID     string   `json:"job_id"`
		Files     []string `json:"files"`
		DiscTotal int      `json:"disc_total"`
		Discs     []disc   `json:"discs"`
	}{DiscTotal: total}
	for n := 1; n <= total; n++ {
		id, ok := discs[n]
		if !ok {
			continue
		}
		name := filepath.Join(dir, strconv.Itoa(n)+"-01 - Track.flac")
		if err := os.WriteFile(name, []byte("flac"), 0o644); err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(name)
		manifest.JobID = id
		manifest.Files = append(manifest.Files, base)
		manifest.Discs = append(manifest.Discs, disc{Disc: n, JobID: id, Files: []string{base}})
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".cuearr-publication.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func discJob(id, outDir, importStatus string) domain.Job {
	return domain.Job{ID: id, Fingerprint: "fp-" + id, Status: domain.JobCompleted, OutDir: outDir, ImportStatus: importStatus}
}

func TestAfterSplitCompleteSkipsIncompleteDiscGroup(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	writeDiscGroupManifest(t, out, 2, map[int]string{1: "disc-1"})
	job := discJob("disc-1", out, domain.ImportNone)
	store := newImportStore(t, job)
	client := &fakeLidarrClient{}
	service := app.ImportService{Store: store, Client: client}

	got, err := service.AfterSplitComplete(ctx, job, enabledImportSettings())
	if err != nil {
		t.Fatal(err)
	}
	if len(client.paths) != 0 {
		t.Fatalf("Lidarr was asked to import a partial box set: %v", client.paths)
	}
	if got.ImportStatus != domain.ImportSkipped || !strings.Contains(got.ImportError, "waiting for disc 2 of 2") {
		t.Fatalf("import status=%q error=%q", got.ImportStatus, got.ImportError)
	}
	assertStoredJob(t, store, got)

	// The safety-net poller only retries none/failed imports, so a skipped disc
	// is not sent to Lidarr on every cycle.
	settings := enabledImportSettings()
	settings.LidarrPollIntervalSec = 30
	if n, err := service.PollPendingImports(ctx, settings); err != nil || n != 0 || len(client.paths) != 0 {
		t.Fatalf("poll n=%d err=%v paths=%v", n, err, client.paths)
	}
}

func TestPollPendingImportsDoesNotSendFailedPartialDiscGroup(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	writeDiscGroupManifest(t, out, 3, map[int]string{1: "disc-1", 3: "disc-3"})
	job := discJob("disc-3", out, domain.ImportFailed)
	store := newImportStore(t, job)
	client := &fakeLidarrClient{}
	settings := enabledImportSettings()
	settings.LidarrPollIntervalSec = 30
	if _, err := (app.ImportService{Store: store, Client: client}).PollPendingImports(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if len(client.paths) != 0 {
		t.Fatalf("poller sent a box set that still lacks disc 2: %v", client.paths)
	}
}

func TestAfterSplitCompleteLastDiscImportsAndMarksSiblings(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	writeDiscGroupManifest(t, out, 2, map[int]string{1: "disc-1", 2: "disc-2"})
	first := discJob("disc-1", out, domain.ImportSkipped)
	first.ImportError = "waiting for disc 2 of 2"
	last := discJob("disc-2", out, domain.ImportNone)
	other := discJob("other-album", t.TempDir(), domain.ImportSkipped)
	store := newImportStore(t, first, last, other)
	now := time.Date(2026, 12, 14, 11, 19, 13, 0, time.UTC)
	client := &fakeLidarrClient{}
	service := app.ImportService{Store: store, Client: client, Clock: func() time.Time { return now }}

	got, err := service.AfterSplitComplete(ctx, last, enabledImportSettings())
	if err != nil {
		t.Fatal(err)
	}
	if got.ImportStatus != domain.ImportImported || len(client.paths) != 1 || client.paths[0] != out {
		t.Fatalf("import status=%q paths=%v", got.ImportStatus, client.paths)
	}
	sibling, err := store.Get(ctx, "disc-1")
	if err != nil {
		t.Fatal(err)
	}
	if sibling.ImportStatus != domain.ImportImported || sibling.ImportError != "" || !sibling.ImportFinishedAt.Equal(now) {
		t.Fatalf("sibling import status=%q error=%q finished=%v", sibling.ImportStatus, sibling.ImportError, sibling.ImportFinishedAt)
	}
	untouched, err := store.Get(ctx, "other-album")
	if err != nil {
		t.Fatal(err)
	}
	if untouched.ImportStatus != domain.ImportSkipped {
		t.Fatalf("unrelated job changed: %q", untouched.ImportStatus)
	}
}

func TestRequestImportForJobSendsPartialDiscGroupWhenAsked(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	writeDiscGroupManifest(t, out, 2, map[int]string{1: "disc-1"})
	job := discJob("disc-1", out, domain.ImportSkipped)
	store := newImportStore(t, job)
	client := &fakeLidarrClient{}
	got, err := (app.ImportService{Store: store, Client: client}).RequestImportForJob(ctx, job.ID, enabledImportSettings())
	if err != nil {
		t.Fatal(err)
	}
	if got.ImportStatus != domain.ImportImported || len(client.paths) != 1 {
		t.Fatalf("manual request status=%q paths=%v", got.ImportStatus, client.paths)
	}
}
