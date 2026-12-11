package main

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
)

// TestCuearrRestoreUpgradesEveryReleasedSchema runs the operator command
// (`cuearr restore --from`) on a backup written by every released schema in
// testdata/schemas, then the startup steps. The detailed per-column checks
// live in internal/adapters/store/sqlite/upgrade_matrix_test.go (#39).
func TestCuearrRestoreUpgradesEveryReleasedSchema(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "schemas", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("schema fixtures: %v (%d files)", err, len(files))
	}
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".sql")
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			backup := filepath.Join(dir, name+".db")
			script, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite", backup)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(string(script)); err != nil {
				t.Fatal(err)
			}
			var want int
			if err := db.QueryRow("SELECT COUNT(*) FROM jobs").Scan(&want); err != nil {
				t.Fatal(err)
			}
			db.Close()

			cfg, data := writeDataConfig(t, dir, "data")
			if err := runRestore([]string{"--config", cfg, "--from", backup}, log); err != nil {
				t.Fatalf("cuearr restore: %v", err)
			}
			store, err := sqlite.Open(filepath.Join(data, "cuearr.db"))
			if err != nil {
				t.Fatalf("startup: %v", err)
			}
			defer store.Close()
			if _, err := store.RecoverRunning(ctx); err != nil {
				t.Fatal(err)
			}
			jobs, err := store.List(ctx, 1000)
			if err != nil || len(jobs) != want {
				t.Fatalf("jobs=%d want %d err=%v", len(jobs), want, err)
			}
			for _, j := range jobs {
				if j.Status == domain.JobRunning {
					t.Errorf("job %s stuck running after startup", j.ID)
				}
			}
			if v, err := store.SchemaVersion(ctx); err != nil || v != sqlite.SchemaVersion {
				t.Fatalf("schema=%d err=%v", v, err)
			}
		})
	}
}
