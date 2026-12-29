package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

func TestPreferFLACCue(t *testing.T) {
	cue := func(image string) string {
		return "FILE \"" + image + "\" WAVE\n TRACK 01 AUDIO\n INDEX 01 00:00:00\n TRACK 02 AUDIO\n INDEX 01 00:03:00\n"
	}
	for _, tc := range []struct {
		name       string
		alternates map[string]string
		prefer     bool
		want       bool
	}{
		{"off", map[string]string{"WAV.cue": cue("album.wav")}, false, false},
		{"existing WAV alternates", map[string]string{"WAV.cue": cue("album.wav"), "album.wav": "synthetic WAV identity"}, true, true},
		{"missing WAV still alternates", map[string]string{"WAV.cue": cue("album.wav")}, true, true},
		{"case insensitive extension", map[string]string{"WAV.CUE": cue("ALBUM.WAV")}, true, true},
		{"two FLAC sheets", map[string]string{"other.cue": cue("album.flac")}, true, false},
		{"unrelated WAV", map[string]string{"disc2.cue": cue("disc2.wav")}, true, false},
		{"unknown sheet", map[string]string{"other.cue": "junk"}, true, false},
		{"unsafe reference", map[string]string{"WAV.cue": cue("../album.wav")}, true, false},
		{"mixed alternatives", map[string]string{"WAV.cue": cue("album.wav"), "other.cue": cue("album.flac")}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{"FLAC.cue": cue("album.flac"), "album.flac": "synthetic image identity"}
			for name, contents := range tc.alternates {
				files[name] = contents
			}
			var entries []domain.DirEntry
			for name, contents := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
					t.Fatal(err)
				}
				entries = append(entries, domain.DirEntry{Name: name})
			}
			list := func(string) ([]domain.DirEntry, error) { return entries, nil }
			plan, err := app.DetectAlbumWithPreference(context.Background(), dir, os.ReadFile, list, nil, nil, tc.prefer)
			if tc.want {
				if err != nil || filepath.Base(plan.CuePath) != "FLAC.cue" || filepath.Base(plan.ImagePath) != "album.flac" {
					t.Fatalf("plan=%+v err=%v", plan, err)
				}
				// Same selected sheet produces the same fingerprint as the old single-CUE workflow.
				single := func(string) ([]domain.DirEntry, error) {
					return []domain.DirEntry{{Name: "FLAC.cue"}, {Name: "album.flac"}}, nil
				}
				original, err := app.DetectAlbum(context.Background(), dir, os.ReadFile, single, nil, nil)
				if err != nil || original.Fingerprint != plan.Fingerprint {
					t.Fatalf("fingerprint changed: %v", err)
				}
			} else if !errors.Is(err, domain.ErrAmbiguousCue) {
				t.Fatalf("want ambiguous, got %v", err)
			}
			for name, contents := range files {
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || string(data) != contents {
					t.Fatalf("source changed: %s (%v)", name, err)
				}
			}
		})
	}
}
