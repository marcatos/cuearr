package domain_test

import (
	"testing"

	"github.com/marcatos/cuearr/internal/domain"
)

func TestStripAlbumDiscMarker(t *testing.T) {
	cases := []struct {
		title string
		disc  int
		want  string
		ok    bool
	}{
		{"Album (CD2)", 2, "Album", true},
		{"Album (Disc 2)", 2, "Album", true},
		{"Album [Disc 2 of 3]", 2, "Album", true},
		{"Album {Disk 2}", 2, "Album", true},
		{"Album - CD 2", 2, "Album", true},
		{"Album – Disc 2/3", 2, "Album", true},
		{"Album, CD1", 1, "Album", true},
		{"Album CD2", 2, "Album", true},
		{"Live (Deluxe) Disc 1", 1, "Live (Deluxe)", true},
		{"Album (CD1)", 2, "Album (CD1)", false},   // marker names another disc
		{"AlbumCD2", 2, "AlbumCD2", false},         // glued to a word
		{"Album (CD2", 2, "Album (CD2", false},     // unpaired bracket
		{"Album CD2)", 2, "Album CD2)", false},     // unpaired bracket
		{"Album (CD2]", 2, "Album (CD2]", false},   // mismatched bracket
		{"Disc 2", 2, "Disc 2", false},             // nothing left
		{"CD2 Sessions", 2, "CD2 Sessions", false}, // marker not at the end
		{"Album", 1, "Album", false},
		{"Album CD 2008", 2, "Album CD 2008", false},
	}
	for _, c := range cases {
		got, ok := domain.StripAlbumDiscMarker(c.title, c.disc)
		if got != c.want || ok != c.ok {
			t.Errorf("StripAlbumDiscMarker(%q, %d) = %q, %v; want %q, %v", c.title, c.disc, got, ok, c.want, c.ok)
		}
	}
}

func TestWithDiscHint_StripsMatchingTitleMarker(t *testing.T) {
	cue := "PERFORMER \"Band\"\nTITLE \"Box (CD2)\"\nFILE \"a.flac\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n"
	sheet, err := domain.ParseCue([]byte(cue))
	if err != nil {
		t.Fatal(err)
	}
	got := sheet.WithDiscHint("/music/Box/CD2/a.cue")
	if got.Title != "Box" {
		t.Fatalf("title=%q", got.Title)
	}
	if got.Tracks[0].Disc != 2 {
		t.Fatalf("disc=%d", got.Tracks[0].Disc)
	}
	dir, ok := domain.AlbumDir(got)
	if !ok || dir != "Band - Box" {
		t.Fatalf("album dir=%q %v", dir, ok)
	}
}

func TestWithDiscHint_KeepsTitleWhenDiscDisagrees(t *testing.T) {
	cue := "REM DISCNUMBER 2\nPERFORMER \"Band\"\nTITLE \"Box (CD1)\"\nFILE \"a.flac\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n"
	sheet, err := domain.ParseCue([]byte(cue))
	if err != nil {
		t.Fatal(err)
	}
	if got := sheet.WithDiscHint("/music/a.cue"); got.Title != "Box (CD1)" {
		t.Fatalf("title=%q", got.Title)
	}
}

func TestWithDiscHint_MultiDiscSheetKeepsTitle(t *testing.T) {
	cue := "PERFORMER \"Band\"\nTITLE \"Box CD2\"\nREM DISCNUMBER 1\nFILE \"1.flac\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\nREM DISCNUMBER 2\nFILE \"2.flac\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n"
	sheet, err := domain.ParseCue([]byte(cue))
	if err != nil {
		t.Fatal(err)
	}
	if got := sheet.WithDiscHint("/music/a.cue"); got.Title != "Box CD2" {
		t.Fatalf("title=%q", got.Title)
	}
}
