package sqlite_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
	_ "modernc.org/sqlite"
)

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "cuearr.db")
	store, err := sqlite.Open(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	job := domain.Job{
		ID: "kept", Fingerprint: "kept-fp", CuePath: "/album/a.cue", ImagePath: "/album/a.flac",
		Status: domain.JobCompleted, CreatedAt: time.Now().UTC(),
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	version, err := store.SchemaVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if version != sqlite.SchemaVersion {
		t.Fatalf("schema=%d", version)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	backupPath := filepath.Join(dir, "cuearr.db.bak")
	store, err = sqlite.Open(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Backup(ctx, backupPath); err != nil {
		t.Fatal(err)
	}
	if err := store.Backup(ctx, backupPath); err == nil {
		t.Fatal("expected existing backup to be refused")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	restoredPath := filepath.Join(dir, "restored.db")
	if err := sqlite.RestoreFile(ctx, backupPath, restoredPath); err != nil {
		t.Fatal(err)
	}
	restored, err := sqlite.Open(restoredPath)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	got, err := restored.Get(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Fingerprint != job.Fingerprint || got.Status != domain.JobCompleted {
		t.Fatalf("restored=%+v", got)
	}
}

func TestRestoreRefusesLockedDatabase(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dest := filepath.Join(dir, "live.db")
	store, err := sqlite.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	backup := filepath.Join(dir, "ok.db")
	if err := store.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	holder, err := sql.Open("sqlite", dest)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if _, err := holder.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer holder.ExecContext(ctx, "ROLLBACK")

	err = sqlite.RestoreFile(ctx, backup, dest)
	if err == nil || !strings.Contains(err.Error(), "stop cuearr") {
		t.Fatalf("err=%v", err)
	}
}

func TestRestoreRejectsNonDatabase(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(src, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := sqlite.RestoreFile(context.Background(), src, filepath.Join(dir, "out.db"))
	if err == nil {
		t.Fatal("expected integrity failure")
	}
}

func TestOpenRecordsSchemaVersionOnLegacyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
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
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	version, err := store.SchemaVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version != sqlite.SchemaVersion {
		t.Fatalf("schema=%d", version)
	}
}

func TestOpenAddsTimestampColumnsMissingFromAHandMadeTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bare.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE jobs (id TEXT PRIMARY KEY, fingerprint TEXT NOT NULL UNIQUE,
		cue_path TEXT NOT NULL, image_path TEXT NOT NULL, out_dir TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL, engine TEXT NOT NULL DEFAULT '', log_text TEXT NOT NULL DEFAULT '',
		error_text TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO jobs (id, fingerprint, cue_path, image_path, status, created_at)
		VALUES ('j', 'fp', '/a.cue', '/a.flac', 'queued', '2026-09-10T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if got, err := store.Get(context.Background(), "j"); err != nil || got.Status != domain.JobQueued {
		t.Fatalf("job=%+v err=%v", got, err)
	}
}
