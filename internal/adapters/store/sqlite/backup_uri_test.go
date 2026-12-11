package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestFileURIKeepsDriveAndUNCPathsOutOfTheAuthority(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/data/cuearr.db", "file:///data/cuearr.db?mode=ro"},
		{"C:/Users/Nori/AppData/Local/Temp/cuearr.db", "file:///C:/Users/Nori/AppData/Local/Temp/cuearr.db?mode=ro"},
		{"//nas/share/cuearr.db", "file:////nas/share/cuearr.db?mode=ro"},
		{"/a b/x#1?.db", "file:///a%20b/x%231%3F.db?mode=ro"},
		{"/50%/it's.db", "file:///50%25/it%27s.db?mode=ro"},
	}
	for _, c := range cases {
		if got := fileURI(c.in, "mode=ro"); got != c.want {
			t.Errorf("fileURI(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// writeJobsDB creates a minimal database verifyBackup accepts.
func writeJobsDB(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE jobs (id TEXT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
}

// TestVerifyBackupAcceptsAwkwardFileNames covers the characters that break a
// naively built SQLite URI: spaces, '#', '?', '%' and quotes.
func TestVerifyBackupAcceptsAwkwardFileNames(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"plain.db", "with space.db", "hash#1.db", "pct%20.db", "it's.db", "q?.db"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			continue // the filesystem refuses this name (e.g. '?' on Windows)
		}
		// Build under a safe name: the plain driver DSN treats '?' as the
		// start of its own query parameters.
		safe := filepath.Join(dir, "build.db")
		writeJobsDB(t, safe)
		if err := os.Rename(safe, path); err != nil {
			t.Fatal(err)
		}
		if err := verifyBackup(context.Background(), path); err != nil {
			t.Errorf("verifyBackup(%q): %v", name, err)
		}
	}
}

// TestRestoreFileAcceptsRelativeBackupPath reproduces the Windows failure on
// every OS: before the fix a relative path became "file://backups/x.db",
// SQLite read "backups" as the URI authority and modernc returned
// "out of memory".
func TestRestoreFileAcceptsRelativeBackupPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("backups", 0o755); err != nil {
		t.Fatal(err)
	}
	writeJobsDB(t, filepath.Join("backups", "cuearr.db"))
	if err := RestoreFile(context.Background(), filepath.Join("backups", "cuearr.db"), filepath.Join(dir, "restored.db")); err != nil {
		t.Fatalf("restore from relative path: %v", err)
	}
}
