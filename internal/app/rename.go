package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/marcatos/cuearr/internal/domain"
)

// renameSplitTracks replaces splitter file names with CUE track names.
// Output order follows the sorted source names, which matches shntool's
// split-track01, split-track02 sequence.
func RenameSplitTracks(files []string, sheet domain.CueSheet) ([]string, error) {
	if len(files) != len(sheet.Tracks) {
		return nil, fmt.Errorf("rename split tracks: %d files for %d cue tracks", len(files), len(sheet.Tracks))
	}
	ordered := append([]string(nil), files...)
	sort.Slice(ordered, func(i, j int) bool {
		return filepath.Base(ordered[i]) < filepath.Base(ordered[j])
	})
	renamed := make([]string, len(ordered))
	for i, src := range ordered {
		dst := filepath.Join(filepath.Dir(src), domain.TrackFileName(sheet.Tracks[i]))
		if filepath.Clean(src) != filepath.Clean(dst) {
			if err := os.Rename(src, dst); err != nil {
				return nil, fmt.Errorf("rename %q to %q: %w", src, dst, err)
			}
		}
		renamed[i] = dst
	}
	return renamed, nil
}
