package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Backup writes a consistent copy of the open database to destPath.
// The destination must not already exist.
func (s *Store) Backup(ctx context.Context, destPath string) error {
	if strings.TrimSpace(destPath) == "" {
		return fmt.Errorf("backup destination is required")
	}
	if _, err := os.Stat(destPath); err == nil {
		return fmt.Errorf("backup destination already exists: %s", destPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("backup destination: %w", err)
	}
	if dir := filepath.Dir(destPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("backup directory: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO "+sqlString(destPath)); err != nil {
		return fmt.Errorf("backup database: %w", err)
	}
	return nil
}

// RestoreFile replaces destPath with a verified backup. Stop cuearr first when
// destPath is the live database.
func RestoreFile(ctx context.Context, backupPath, destPath string) error {
	if err := verifyBackup(ctx, backupPath); err != nil {
		return err
	}
	if err := ensureReplaceable(ctx, destPath); err != nil {
		return err
	}
	partial := destPath + ".partial"
	if err := os.Remove(partial); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove partial restore: %w", err)
	}
	if err := copyFile(backupPath, partial); err != nil {
		return err
	}
	if err := os.Rename(partial, destPath); err != nil {
		_ = os.Remove(partial)
		return fmt.Errorf("replace database: %w", err)
	}
	return nil
}

// FileRestorer adapts RestoreFile to the application port.
type FileRestorer struct{}

func (FileRestorer) Restore(ctx context.Context, backupPath, destPath string) error {
	return RestoreFile(ctx, backupPath, destPath)
}

func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var version int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("schema version: %w", err)
	}
	return version, nil
}

func verifyBackup(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		return fmt.Errorf("open backup: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("backup is not a sqlite database: %w", err)
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			return fmt.Errorf("read integrity check: %w", err)
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	if len(results) != 1 || results[0] != "ok" {
		return fmt.Errorf("backup integrity check failed")
	}
	var name string
	if err := db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'jobs'`).Scan(&name); err != nil {
		return fmt.Errorf("backup has no jobs table: %w", err)
	}
	return nil
}

func ensureReplaceable(ctx context.Context, destPath string) error {
	if _, err := os.Stat(destPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	db, err := sql.Open("sqlite", destPath)
	if err != nil {
		return fmt.Errorf("open database for restore: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 200"); err != nil {
		return fmt.Errorf("stop cuearr before restore: %w", err)
	}
	if _, err := db.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		return fmt.Errorf("stop cuearr before restore: %w", err)
	}
	_, _ = db.ExecContext(ctx, "ROLLBACK")
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open backup file: %w", err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create restored database: %w", err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy backup: %w", err)
	}
	if err := out.Sync(); err != nil {
		return fmt.Errorf("sync restored database: %w", err)
	}
	return nil
}

// readOnlyDSN opens path read-only through an SQLite URI filename. The path
// is made absolute first: a relative path or a Windows drive path such as
// C:/Users/... would otherwise land in the URI authority ("file://C:/...")
// and SQLite rejects any authority other than empty or "localhost". The
// modernc driver reports that rejection as "out of memory", which is how the
// backup tests failed on Windows.
func readOnlyDSN(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return fileURI(filepath.ToSlash(path), "mode=ro")
}

// fileURI builds "file:///<path>?<query>" from a slash-separated path with an
// empty authority. Drive paths gain a leading slash (file:///C:/db) and UNC
// paths keep theirs (file:////server/share/db), as SQLite expects; url.URL
// percent-encodes '?', '#', '%' and spaces so they stay part of the path.
func fileURI(slashPath, query string) string {
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := url.URL{Scheme: "file", Path: slashPath, RawQuery: query}
	return u.String()
}

func sqlString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// OpenReadOnly opens an existing database with SQLite mode=ro. It never
// creates, migrates or writes the file, so it works while the server is
// stopped or refuses to start.
func OpenReadOnly(path string) (*sql.DB, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("open database read-only: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("open database read-only: %s is a directory", path)
	}
	db, err := sql.Open("sqlite", readOnlyDSN(path))
	if err != nil {
		return nil, fmt.Errorf("open database read-only: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database read-only: %w", err)
	}
	return db, nil
}
