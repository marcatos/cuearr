package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

const DefaultScanDepth = 3

func IsCueSheet(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".cue")
}

func IsLosslessImage(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".flac") ||
		strings.HasSuffix(lower, ".wav") ||
		strings.HasSuffix(lower, ".ape") ||
		strings.HasSuffix(lower, ".wv") ||
		strings.HasSuffix(lower, ".tta")
}

func IsWatchTarget(name string) bool {
	return IsCueSheet(name) || IsLosslessImage(name)
}

func ResolveAlbumDir(eventPath string) string {
	return filepath.Clean(filepath.Dir(eventPath))
}

func WalkCueDirs(ctx context.Context, roots []string, maxDepth int) ([]string, error) {
	if maxDepth <= 0 {
		maxDepth = DefaultScanDepth
	}
	seen := make(map[string]struct{})
	var out []string
	for _, root := range roots {
		root = filepath.Clean(root)
		if err := walkCueDirs(ctx, root, 0, maxDepth, seen, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func walkCueDirs(ctx context.Context, dir string, depth, maxDepth int, seen map[string]struct{}, out *[]string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if albumCandidate(entries) {
		if _, ok := seen[dir]; !ok {
			seen[dir] = struct{}{}
			*out = append(*out, dir)
		}
	}
	if depth >= maxDepth {
		return nil
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		child := filepath.Join(dir, e.Name())
		if err := walkCueDirs(ctx, child, depth+1, maxDepth, seen, out); err != nil {
			return err
		}
	}
	return nil
}

// albumCandidate is true for a folder with a .cue file, or with no .cue and
// exactly one lossless image that is a FLAC or WavPack (it may carry an
// embedded CUE).
func albumCandidate(entries []os.DirEntry) bool {
	images := 0
	flac := false
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if IsCueSheet(e.Name()) {
			return true
		}
		if IsLosslessImage(e.Name()) {
			images++
			lower := strings.ToLower(e.Name())
			flac = strings.HasSuffix(lower, ".flac") || strings.HasSuffix(lower, ".wv")
		}
	}
	return images == 1 && flac
}
