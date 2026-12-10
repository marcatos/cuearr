package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

func TestRenameSplitTracksUsesCueTitles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"split-track02.flac", "split-track01.flac"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sheet := domain.CueSheet{Tracks: []domain.CueTrack{
		{Number: 1, Title: "Proof One"},
		{Number: 2, Title: "Proof Two"},
	}}
	got, err := app.RenameSplitTracks(
		[]string{filepath.Join(dir, "split-track02.flac"), filepath.Join(dir, "split-track01.flac")},
		sheet,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(dir, "01 - Proof One.flac"),
		filepath.Join(dir, "02 - Proof Two.flac"),
	}
	if len(got) != len(want) {
		t.Fatalf("len=%d", len(got))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("file %d=%q want %q", i, got[i], want[i])
		}
		if _, err := os.Stat(want[i]); err != nil {
			t.Fatalf("stat %s: %v", want[i], err)
		}
	}
}
