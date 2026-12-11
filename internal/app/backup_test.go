package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
)

type backupFunc func(context.Context, string) error

func (f backupFunc) Backup(ctx context.Context, dest string) error { return f(ctx, dest) }

type restoreFunc func(context.Context, string, string) error

func (f restoreFunc) Restore(ctx context.Context, backup, dest string) error {
	return f(ctx, backup, dest)
}

func TestBackupDatabaseRequiresDestination(t *testing.T) {
	err := app.BackupDatabase(context.Background(), backupFunc(func(context.Context, string) error {
		t.Fatal("backup called")
		return nil
	}), "  ", discardLog())
	if err == nil || !strings.Contains(err.Error(), "destination") {
		t.Fatalf("err=%v", err)
	}
}

func TestBackupDatabaseReportsAdapterErrors(t *testing.T) {
	called := false
	err := app.BackupDatabase(context.Background(), backupFunc(func(_ context.Context, dest string) error {
		called = true
		if dest != "/tmp/cuearr.db.bak" {
			t.Fatalf("dest=%s", dest)
		}
		return errors.New("disk full")
	}), "/tmp/cuearr.db.bak", discardLog())
	if err == nil || !strings.Contains(err.Error(), "disk full") || !called {
		t.Fatalf("called=%v err=%v", called, err)
	}
}

func TestRestoreDatabaseRequiresBothPaths(t *testing.T) {
	err := app.RestoreDatabase(context.Background(), restoreFunc(func(context.Context, string, string) error {
		t.Fatal("restore called")
		return nil
	}), "", "/data/cuearr.db", discardLog())
	if err == nil {
		t.Fatal("expected error")
	}
}

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
}
