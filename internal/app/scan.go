package app

import (
	"context"

	fsadapter "github.com/marcatos/cuearr/internal/adapters/fs"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func ScanAll(ctx context.Context, watchDirs []string, maxDepth int, onDir func(dir string) error) error {
	dirs, err := fsadapter.WalkCueDirs(ctx, watchDirs, maxDepth)
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := onDir(dir); err != nil {
			return err
		}
	}
	return nil
}

func ScanDir(
	ctx context.Context,
	dir string,
	store ports.JobStore,
	engine string,
	readFile func(string) ([]byte, error),
	listDir func(string) ([]domain.DirEntry, error),
) (domain.Job, bool, error) {
	return ScanDirWithPreference(ctx, dir, store, engine, readFile, listDir, false)
}

// ScanDirWithPreference applies the same optional CUE preference to all scan sources.
func ScanDirWithPreference(ctx context.Context, dir string, store ports.JobStore, engine string, readFile func(string) ([]byte, error), listDir func(string) ([]domain.DirEntry, error), preferFLAC bool) (domain.Job, bool, error) {
	plan, err := DetectAlbumWithPreference(ctx, dir, readFile, listDir, nil, nil, preferFLAC)
	if err != nil {
		return domain.Job{}, false, err
	}
	return Enqueue(ctx, store, plan, engine)
}

// ScanAllDirs lists album candidate folders under roots at the default depth.
func ScanAllDirs(ctx context.Context, roots []string) ([]string, error) {
	return fsadapter.WalkCueDirs(ctx, roots, fsadapter.DefaultScanDepth)
}
