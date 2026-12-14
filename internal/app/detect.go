package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	fsadapter "github.com/marcatos/cuearr/internal/adapters/fs"
	"github.com/marcatos/cuearr/internal/domain"
)

func DetectAlbum(
	ctx context.Context,
	dir string,
	readFile func(string) ([]byte, error),
	listDir func(string) ([]domain.DirEntry, error),
	statFile func(string) (domain.FileStat, error),
	hashFile func(string) (string, error),
) (domain.SplitPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.SplitPlan{}, err
	}
	if statFile == nil {
		statFile = statImageFile
	}
	if hashFile == nil {
		hashFile = func(path string) (string, error) { return domain.HashFileContent(ctx, path) }
	}

	entries, err := listDir(dir)
	if err != nil {
		return domain.SplitPlan{}, err
	}

	cueName, err := domain.PickSingleCueFile(entries)
	if err != nil {
		return domain.SplitPlan{}, err
	}
	if cueName == "" {
		return detectEmbeddedCue(ctx, dir, entries, statFile, hashFile)
	}

	cuePath := filepath.Join(dir, cueName)
	cueBytes, err := readFile(cuePath)
	if err != nil {
		return domain.SplitPlan{}, err
	}

	sheet, err := domain.ParseCue(cueBytes)
	if err != nil {
		return domain.SplitPlan{}, err
	}
	sheet = sheet.WithDiscHint(cuePath)

	plan, err := domain.BuildSplitPlan(dir, sheet, entries)
	if err != nil {
		return domain.SplitPlan{}, err
	}

	paths := plan.ImagePaths
	if len(paths) == 0 {
		paths = []string{plan.ImagePath}
	}
	images := make([]domain.ImageFingerprint, 0, len(paths))
	for _, imagePath := range paths {
		img, err := imageIdentity(imagePath, statFile, hashFile)
		if err != nil {
			return domain.SplitPlan{}, err
		}
		images = append(images, domain.ImageFingerprint{Path: imagePath, Identity: img})
	}
	if err := ctx.Err(); err != nil {
		return domain.SplitPlan{}, err
	}
	plan.Fingerprint = domain.FingerprintAlbum(plan.CuePath, cueBytes, images)
	return plan, nil
}

func statImageFile(path string) (domain.FileStat, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return domain.FileStat{}, err
	}
	return domain.FileStat{
		Size:            fi.Size(),
		ModTimeUnixNano: fi.ModTime().UnixNano(),
	}, nil
}

func imageIdentity(imagePath string, statFile func(string) (domain.FileStat, error), hashFile func(string) (string, error)) (domain.ImageIdentity, error) {
	st, err := statFile(imagePath)
	if err != nil {
		return domain.ImageIdentity{}, err
	}
	start := time.Now()
	contentHash, err := hashFile(imagePath)
	if err != nil {
		return domain.ImageIdentity{}, err
	}
	slog.Default().Info("image hashed for fingerprint",
		"path", imagePath,
		"bytes", st.Size,
		"duration_ms", time.Since(start).Milliseconds(),
	)
	return domain.ImageIdentity{
		Size:            st.Size,
		ModTimeUnixNano: st.ModTimeUnixNano,
		ContentSHA256:   contentHash,
	}, nil
}

// detectEmbeddedCue handles a folder with no .cue file and exactly one
// lossless image, which is a FLAC carrying its own CUE sheet (CUESHEET Vorbis
// comment or CUESHEET metadata block) or a WavPack carrying an APEv2
// Cuesheet item. A sidecar .cue always wins because
// this path only runs when the folder has none. The job's CuePath is the FLAC
// itself; the runner extracts the sheet again into the staging directory.
func detectEmbeddedCue(
	ctx context.Context,
	dir string,
	entries []domain.DirEntry,
	statFile func(string) (domain.FileStat, error),
	hashFile func(string) (string, error),
) (domain.SplitPlan, error) {
	flacName, ok := singleEmbeddedCueImage(entries)
	if !ok {
		return domain.SplitPlan{}, domain.ErrImageNotFound
	}
	flacPath := filepath.Join(dir, flacName)
	start := time.Now()
	embedded, err := domain.ReadEmbeddedCueFile(flacPath)
	if err != nil {
		// Unreadable or still-downloading metadata is "no album yet": the next
		// filesystem event or scan looks again.
		return domain.SplitPlan{}, fmt.Errorf("%w: %s: %v", domain.ErrImageNotFound, flacName, err)
	}
	cueBytes, err := domain.EmbeddedCueSheet(flacName, embedded)
	if err != nil {
		return domain.SplitPlan{}, err
	}
	sheet, err := domain.ParseCue(cueBytes)
	if err != nil {
		return domain.SplitPlan{}, err
	}
	slog.Default().Info("embedded CUE sheet found",
		"path", flacPath,
		"tracks", len(sheet.Tracks),
		"duration_ms", time.Since(start).Milliseconds(),
	)
	img, err := imageIdentity(flacPath, statFile, hashFile)
	if err != nil {
		return domain.SplitPlan{}, err
	}
	if err := ctx.Err(); err != nil {
		return domain.SplitPlan{}, err
	}
	plan := domain.SplitPlan{
		CuePath:    flacPath,
		ImagePath:  flacPath,
		ImagePaths: []string{flacPath},
		WorkDir:    dir,
		Tracks:     append([]domain.CueTrack(nil), sheet.Tracks...),
	}
	plan.Fingerprint = domain.FingerprintAlbum(flacPath, cueBytes, []domain.ImageFingerprint{{Path: flacPath, Identity: img}})
	return plan, nil
}

// singleEmbeddedCueImage returns the only lossless image in entries when it
// is a FLAC or WavPack, the formats that can carry an embedded CUE sheet.
func singleEmbeddedCueImage(entries []domain.DirEntry) (string, bool) {
	name := ""
	for _, e := range entries {
		if !fsadapter.IsLosslessImage(e.Name) {
			continue
		}
		if name != "" {
			return "", false
		}
		name = e.Name
	}
	if name == "" || !domain.IsEmbeddedCuePath(name) {
		return "", false
	}
	return name, true
}
