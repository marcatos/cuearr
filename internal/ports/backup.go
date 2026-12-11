package ports

import "context"

// DatabaseBackup copies the live queue database without blocking writers longer
// than SQLite's own checkpoint.
type DatabaseBackup interface {
	Backup(ctx context.Context, destPath string) error
}

// DatabaseRestore replaces a database file from a verified backup.
type DatabaseRestore interface {
	Restore(ctx context.Context, backupPath, destPath string) error
}
