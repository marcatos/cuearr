package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

// BackupDatabase copies the queue database to destPath.
func BackupDatabase(ctx context.Context, db ports.DatabaseBackup, destPath string, log *slog.Logger) error {
	log = loggerOrDefault(log)
	destPath = strings.TrimSpace(destPath)
	if destPath == "" {
		return fmt.Errorf("backup destination is required")
	}
	start := time.Now()
	log.Info("database backup started", "dest", destPath)
	if err := db.Backup(ctx, destPath); err != nil {
		log.Error("database backup failed", "dest", destPath, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	log.Info("database backup finished", "dest", destPath, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

// RestoreDatabase replaces destPath from a verified backup. The server that
// has destPath open must be stopped first.
func RestoreDatabase(ctx context.Context, db ports.DatabaseRestore, backupPath, destPath string, log *slog.Logger) error {
	log = loggerOrDefault(log)
	backupPath = strings.TrimSpace(backupPath)
	destPath = strings.TrimSpace(destPath)
	if backupPath == "" || destPath == "" {
		return fmt.Errorf("backup and destination paths are required")
	}
	start := time.Now()
	log.Info("database restore started", "backup", backupPath, "dest", destPath)
	if err := db.Restore(ctx, backupPath, destPath); err != nil {
		log.Error("database restore failed", "backup", backupPath, "dest", destPath, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	log.Info("database restore finished", "dest", destPath, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func loggerOrDefault(log *slog.Logger) *slog.Logger {
	if log == nil {
		return slog.Default()
	}
	return log
}
