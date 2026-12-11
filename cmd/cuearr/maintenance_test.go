package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"context"
	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
)

func TestBackupCommandCopiesTheConfiguredDatabase(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(filepath.Join(data, "cuearr.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(context.Background(), domain.Job{
		ID: "cli", Fingerprint: "cli-fp", CuePath: "/a.cue", ImagePath: "/a.flac",
		Status: domain.JobQueued,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "cuearr.yaml")
	if err := os.WriteFile(cfgPath, []byte("data_dir: "+data+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "copy.db")
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	if err := runBackup([]string{"--config", cfgPath, "--out", dest}, log); err != nil {
		t.Fatal(err)
	}
	opened, err := sqlite.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	got, err := opened.Get(context.Background(), "cli")
	if err != nil {
		t.Fatal(err)
	}
	if got.Fingerprint != "cli-fp" {
		t.Fatalf("fingerprint=%s", got.Fingerprint)
	}
}
