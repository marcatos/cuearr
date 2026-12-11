package main

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
)

func writeDataConfig(t *testing.T, dir, name string) (cfgPath, dataDir string) {
	t.Helper()
	dataDir = filepath.Join(dir, name)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath = filepath.Join(dir, name+".yaml")
	if err := os.WriteFile(cfgPath, []byte("data_dir: "+dataDir+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfgPath, dataDir
}

// TestBackupRestoreMigrateKeepsQueueAndSettings is the documented operator
// path in docs/sqlite-backup.md: hot `cuearr backup` of a populated
// database, `cuearr restore` into a fresh data_dir, then the startup steps
// (open + migrations + running-job recovery). Every job, its attempt
// history, its Lidarr import state, and the settings must survive.
func TestBackupRestoreMigrateKeepsQueueAndSettings(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	srcCfg, srcData := writeDataConfig(t, dir, "old")
	dstCfg, dstData := writeDataConfig(t, dir, "new")
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	at := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	jobs := []domain.Job{
		{ID: "queued", Fingerprint: "fp-q", CuePath: "/in/q/a.cue", ImagePath: "/in/q/a.flac", Status: domain.JobQueued, CreatedAt: at},
		{ID: "running", Fingerprint: "fp-r", CuePath: "/in/r/a.cue", ImagePath: "/in/r/a.flac", Status: domain.JobRunning, CreatedAt: at, StartedAt: at.Add(time.Minute), AttemptCount: 1},
		{ID: "failed", Fingerprint: "fp-f", CuePath: "/in/f/a.cue", ImagePath: "/in/f/a.wav", Status: domain.JobFailed, Error: "flac: decode error",
			CreatedAt: at, StartedAt: at, FinishedAt: at.Add(time.Minute), AvailableAt: at.Add(2 * time.Minute), AttemptCount: 2,
			AttemptLog: []domain.JobAttempt{{Number: 1, At: at, Error: "first"}, {Number: 2, At: at.Add(time.Minute), Error: "flac: decode error"}}},
		{ID: "completed", Fingerprint: "fp-c", CuePath: "/in/c/a.cue", ImagePath: "/in/c/a.flac", OutDir: "/out/Artist - Album (2020)",
			Status: domain.JobCompleted, Engine: "shntool", Log: "output files:\n- 01 - One.flac",
			CreatedAt: at, StartedAt: at, FinishedAt: at.Add(time.Minute), AttemptCount: 1,
			ImportStatus: "requested", ImportRequestedAt: at.Add(2 * time.Minute), LidarrCommandID: 4242},
	}
	live, err := sqlite.Open(filepath.Join(srcData, "cuearr.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		if _, err := live.Create(ctx, job); err != nil {
			t.Fatal(err)
		}
		if err := live.Update(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	settings := domain.Settings{
		WatchDirs: []string{"/in"}, OutDir: "/out", Engine: "shntool", Pregap: domain.PregapKeep,
		LidarrURL: "http://lidarr:8686", LidarrImportEnabled: true, MaxRetries: 5, MinFreeMB: 1024,
		LidarrPathMap: []domain.PathMapRule{{From: "/out", To: "/downloads"}},
	}
	if err := live.Settings().Put(ctx, settings); err != nil {
		t.Fatal(err)
	}
	wantSettings, err := live.Settings().Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantJobs := map[string]domain.Job{}
	for _, job := range jobs {
		got, err := live.Get(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		wantJobs[job.ID] = got
	}

	// Hot backup: the live store stays open, as with a running `cuearr serve`.
	backup := filepath.Join(dir, "cuearr-backup.db")
	if err := runBackup([]string{"--config", srcCfg, "--out", backup}, log); err != nil {
		t.Fatal(err)
	}
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	if err := runRestore([]string{"--config", dstCfg, "--from", backup}, log); err != nil {
		t.Fatal(err)
	}

	// Startup on the restored file: open runs migrations, then the worker
	// puts interrupted running jobs back in the queue.
	restored, err := sqlite.Open(filepath.Join(dstData, "cuearr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if v, err := restored.SchemaVersion(ctx); err != nil || v != sqlite.SchemaVersion {
		t.Fatalf("schema=%d err=%v", v, err)
	}
	recovered, err := restored.RecoverRunning(ctx)
	if err != nil || recovered != 1 {
		t.Fatalf("recovered=%d err=%v", recovered, err)
	}
	for id, want := range wantJobs {
		got, err := restored.Get(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if id == "running" {
			if got.Status != domain.JobQueued || got.AttemptCount != want.AttemptCount {
				t.Fatalf("running job after restart=%+v", got)
			}
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s changed:\n got=%+v\nwant=%+v", id, got, want)
		}
	}
	listed, err := restored.List(ctx, 100)
	if err != nil || len(listed) != len(jobs) {
		t.Fatalf("list=%d err=%v", len(listed), err)
	}
	gotSettings, err := restored.Settings().Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotSettings, wantSettings) {
		t.Fatalf("settings:\n got=%+v\nwant=%+v", gotSettings, wantSettings)
	}
	// A restored completed fingerprint must still deduplicate the album.
	if dup, err := restored.FindByFingerprint(ctx, "fp-c"); err != nil || dup.ID != "completed" {
		t.Fatalf("fingerprint lookup=%+v err=%v", dup, err)
	}
}

// TestRestoreLegacyBackupMigratesOnStartup restores a backup taken by a
// pre-migration binary (the first SQLite schema: no schema_migrations, no
// attempt, import, retry or Lidarr command columns)
// and checks that startup upgrades it in place without losing jobs.
func TestRestoreLegacyBackupMigratesOnStartup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dstCfg, dstData := writeDataConfig(t, dir, "new")
	legacy := filepath.Join(dir, "legacy-backup.db")
	db, err := sql.Open("sqlite", legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE jobs (
		id TEXT PRIMARY KEY,
		fingerprint TEXT NOT NULL UNIQUE,
		cue_path TEXT NOT NULL,
		image_path TEXT NOT NULL,
		out_dir TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		engine TEXT NOT NULL DEFAULT '',
		log_text TEXT NOT NULL DEFAULT '',
		error_text TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		started_at TEXT,
		finished_at TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, created_at)
		VALUES ('old', 'fp-old', '/in/a.cue', '/in/a.flac', '/out/A - B', 'completed', 'shntool', '2026-09-10T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	if err := runRestore([]string{"--config", dstCfg, "--from", legacy}, log); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(filepath.Join(dstData, "cuearr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if v, err := store.SchemaVersion(ctx); err != nil || v != sqlite.SchemaVersion {
		t.Fatalf("schema=%d err=%v", v, err)
	}
	got, err := store.Get(ctx, "old")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.JobCompleted || got.OutDir != "/out/A - B" || got.Fingerprint != "fp-old" {
		t.Fatalf("job=%+v", got)
	}
	// The migrated store accepts new writes that use the added columns.
	got.LidarrCommandID = 7
	got.AttemptLog = []domain.JobAttempt{{Number: 1, At: time.Now().UTC().Truncate(time.Second)}}
	if err := store.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
}
