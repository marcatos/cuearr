package domain_test

import (
	"strings"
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

func TestAlbumDirUsesPerformerTitleAndYear(t *testing.T) {
	got, ok := domain.AlbumDir(domain.CueSheet{Performer: "Chris Zabriskie", Title: "Stunt Island", Date: "2011-09-27"})
	if !ok {
		t.Fatal("ok=false")
	}
	if got != "Chris Zabriskie - Stunt Island (2011)" {
		t.Fatalf("dir=%q", got)
	}
}

func TestAlbumDirOmitsYearWhenDateIsAbsent(t *testing.T) {
	got, ok := domain.AlbumDir(domain.CueSheet{Performer: "Cuearr Test", Title: "Path C"})
	if !ok || got != "Cuearr Test - Path C" {
		t.Fatalf("dir=%q ok=%v", got, ok)
	}
}

func TestAlbumDirRejectsMissingNames(t *testing.T) {
	if _, ok := domain.AlbumDir(domain.CueSheet{Title: "Only Album"}); ok {
		t.Fatal("ok=true, want false without a performer")
	}
}

func TestAlbumDirUsesSharedTrackPerformerWhenAlbumPerformerIsMissing(t *testing.T) {
	got, ok := domain.AlbumDir(domain.CueSheet{
		Title: "Night",
		Tracks: []domain.CueTrack{
			{Number: 1, Performer: "Ada Lovelace"},
			{Number: 2, Performer: "Ada Lovelace"},
		},
	})
	if !ok || got != "Ada Lovelace - Night" {
		t.Fatalf("dir=%q ok=%v", got, ok)
	}
}

func TestAlbumDirUsesVariousArtistsWhenTrackPerformersDiffer(t *testing.T) {
	got, ok := domain.AlbumDir(domain.CueSheet{
		Title: "Compilation",
		Date:  "1999",
		Tracks: []domain.CueTrack{
			{Number: 1, Performer: "Ada Lovelace"},
			{Number: 2, Performer: "Grace Hopper"},
		},
	})
	if !ok || got != "Various Artists - Compilation (1999)" {
		t.Fatalf("dir=%q ok=%v", got, ok)
	}
}

func TestAlbumDirKeepsOneFolderForMultipleDiscs(t *testing.T) {
	got, ok := domain.AlbumDir(domain.CueSheet{
		Performer: "Ada Lovelace",
		Title:     "Notes",
		Date:      "1843-01-01",
		Tracks: []domain.CueTrack{
			{Number: 1, Disc: 1, Title: "One"},
			{Number: 1, Disc: 2, Title: "Two"},
		},
	})
	if !ok || got != "Ada Lovelace - Notes (1843)" {
		t.Fatalf("dir=%q ok=%v", got, ok)
	}
}

func TestTrackFileNamePrefixesDisc(t *testing.T) {
	got := domain.TrackFileName(domain.CueTrack{Number: 1, Disc: 2, Title: "Second disc"})
	if got != "2-01 - Second disc.flac" {
		t.Fatalf("name=%q", got)
	}
}

func TestTrackFileNameKeepsUnicode(t *testing.T) {
	got := domain.TrackFileName(domain.CueTrack{Number: 4, Title: "Café — 東京"})
	if got != "04 - Café — 東京.flac" {
		t.Fatalf("name=%q", got)
	}
}

func TestSanitizeFileComponentTruncatesVeryLongNames(t *testing.T) {
	got := domain.SanitizeFileComponent(strings.Repeat("a", 200))
	if len([]rune(got)) != 80 {
		t.Fatalf("len=%d name=%q", len([]rune(got)), got)
	}
}

func TestSanitizeFileComponentRewritesWindowsReservedNames(t *testing.T) {
	if got := domain.SanitizeFileComponent("CON"); got != "CON_" {
		t.Fatalf("name=%q", got)
	}
	if got := domain.SanitizeFileComponent("aux.txt"); got != "aux_.txt" {
		t.Fatalf("name=%q", got)
	}
}
