package domain_test

import (
	"path/filepath"
	"testing"

	"github.com/marcatos/cuearr/internal/domain"
)

func TestTrackFileNameUsesNumberAndTitle(t *testing.T) {
	got := domain.TrackFileName(domain.CueTrack{Number: 2, Title: "Proof Two"})
	if got != "02 - Proof Two.flac" {
		t.Fatalf("name=%q", got)
	}
}

func TestTrackFileNameDropsUnsafeCharacters(t *testing.T) {
	got := domain.TrackFileName(domain.CueTrack{Number: 1, Title: `A/B: "C"*`})
	if got != "01 - A B C.flac" {
		t.Fatalf("name=%q", got)
	}
}

func TestTrackFileNameFallsBackToNumber(t *testing.T) {
	got := domain.TrackFileName(domain.CueTrack{Number: 3, Title: "..."})
	if got != "03.flac" {
		t.Fatalf("name=%q", got)
	}
}

func TestAlbumDirUsesPerformerAndTitle(t *testing.T) {
	got, ok := domain.AlbumDir(domain.CueSheet{Performer: "Cuearr Test", Title: "Path C"})
	if !ok {
		t.Fatal("ok=false")
	}
	want := filepath.Join("Cuearr Test", "Path C")
	if got != want {
		t.Fatalf("dir=%q want %q", got, want)
	}
}

func TestAlbumDirRejectsMissingNames(t *testing.T) {
	if _, ok := domain.AlbumDir(domain.CueSheet{Title: "Only Album"}); ok {
		t.Fatal("ok=true, want false without a performer")
	}
}
