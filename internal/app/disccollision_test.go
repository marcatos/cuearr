package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/marcatos/cuearr/internal/domain"
)

func publishedAlbum(t *testing.T, jobID string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(publicationManifest{JobID: jobID, Files: files})
	if err := os.WriteFile(filepath.Join(dir, publicationFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func discSheet(disc int) domain.CueSheet {
	return domain.CueSheet{Tracks: []domain.CueTrack{{Number: 1, Disc: disc}, {Number: 2, Disc: disc}}}
}

func publishedBoxSet(t *testing.T, total int, files ...string) string {
	t.Helper()
	dir := publishedAlbum(t, "job-cd1", files...)
	data, _ := json.Marshal(publicationManifest{JobID: "job-cd1", Files: files, DiscTotal: total})
	if err := os.WriteFile(filepath.Join(dir, publicationFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func discSheetOf(disc, total int) domain.CueSheet {
	s := discSheet(disc)
	s.DiscTotal = total
	return s
}

func TestCheckDiscCollision_OtherDiscOfSameBoxSetJoins(t *testing.T) {
	dir := publishedAlbum(t, "job-cd1", "1-01 - One.flac", "1-02 - Two.flac")
	if err := checkDiscCollision(dir, "job-cd2", discSheet(2)); err != nil {
		t.Fatalf("err=%v", err)
	}
	kept, err := PreviewDiscJoin(dir, discSheet(2))
	if err != nil || len(kept) != 1 || kept[0] != 1 {
		t.Fatalf("kept=%v err=%v", kept, err)
	}
	if kept, err := PreviewDiscJoin(dir, discSheet(1)); err != nil || len(kept) != 0 {
		t.Fatalf("re-rip of disc 1 keeps nothing: kept=%v err=%v", kept, err)
	}
}

func TestCheckDiscCollision_RejectsDifferentBoxSet(t *testing.T) {
	cases := map[string]struct {
		dir   func(t *testing.T) string
		sheet domain.CueSheet
	}{
		"disc totals differ": {
			dir:   func(t *testing.T) string { return publishedBoxSet(t, 3, "1-01 - One.flac") },
			sheet: discSheetOf(2, 2),
		},
		"disc beyond the published total": {
			dir:   func(t *testing.T) string { return publishedBoxSet(t, 2, "1-01 - One.flac") },
			sheet: discSheet(3),
		},
		"published disc beyond the sheet total": {
			dir:   func(t *testing.T) string { return publishedAlbum(t, "job-cd3", "3-01 - One.flac") },
			sheet: discSheetOf(1, 2),
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := c.dir(t)
			if err := checkDiscCollision(dir, "job-x", c.sheet); !errors.Is(err, ErrDiscCollision) {
				t.Fatalf("err=%v", err)
			}
			if _, err := PreviewDiscJoin(dir, c.sheet); !errors.Is(err, ErrDiscCollision) {
				t.Fatalf("preview err=%v", err)
			}
		})
	}
}

func TestCheckDiscCollision_Allows(t *testing.T) {
	cases := map[string]func(t *testing.T) error{
		"same job retry": func(t *testing.T) error {
			return checkDiscCollision(publishedAlbum(t, "job-cd1", "1-01 - One.flac"), "job-cd1", discSheet(2))
		},
		"re-rip of the same disc": func(t *testing.T) error {
			return checkDiscCollision(publishedAlbum(t, "job-a", "1-01 - One.flac"), "job-b", discSheet(1))
		},
		"sheet without disc numbers": func(t *testing.T) error {
			return checkDiscCollision(publishedAlbum(t, "job-a", "1-01 - One.flac"), "job-b", domain.CueSheet{Tracks: []domain.CueTrack{{Number: 1}}})
		},
		"existing album without disc prefixes": func(t *testing.T) error {
			return checkDiscCollision(publishedAlbum(t, "job-a", "01 - One.flac"), "job-b", discSheet(2))
		},
		"folder already emptied by Lidarr": func(t *testing.T) error {
			dir := publishedAlbum(t, "job-a", "1-01 - One.flac")
			if err := os.Remove(filepath.Join(dir, "1-01 - One.flac")); err != nil {
				t.Fatal(err)
			}
			return checkDiscCollision(dir, "job-b", discSheet(2))
		},
		"no folder yet": func(t *testing.T) error {
			return checkDiscCollision(filepath.Join(t.TempDir(), "missing"), "job-b", discSheet(2))
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			if err := run(t); err != nil {
				t.Fatal(err)
			}
		})
	}
}
