package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/marcatos/cuearr/internal/adapters/config"
	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/app"
)

func runBackup(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	configPath := fs.String("config", "configs/cuearr.yaml", "path to YAML config file")
	out := fs.String("out", "", "destination copy of the SQLite database")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dbPath, err := databasePath(*configPath)
	if err != nil {
		return err
	}
	store, err := sqlite.Open(dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	log.Info("sqlite opened for backup", "path", dbPath)
	return app.BackupDatabase(context.Background(), store, *out, log)
}

func runRestore(args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	configPath := fs.String("config", "configs/cuearr.yaml", "path to YAML config file")
	from := fs.String("from", "", "backup file to restore")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dbPath, err := databasePath(*configPath)
	if err != nil {
		return err
	}
	log.Info("sqlite restore target", "path", dbPath)
	return app.RestoreDatabase(context.Background(), sqlite.FileRestorer{}, *from, dbPath, log)
}

func databasePath(configPath string) (string, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return "", err
	}
	if cfg.DataDir == "" {
		return "", fmt.Errorf("data_dir is required")
	}
	return filepath.Join(cfg.DataDir, "cuearr.db"), nil
}
