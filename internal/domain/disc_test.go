package domain_test

import (
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/domain"
)

func TestDetectDiscMarker(t *testing.T) {
	cases := []struct {
		in          string
		disc, total int
		ok          bool
	}{
		{"CD1", 1, 0, true},
		{"Album (Disc 2)", 2, 0, true},
		{"Album [CD 2 of 3]", 2, 3, true},
		{"Disc-3/4", 3, 4, true},
		{"disk_2", 2, 0, true},
		{"Live CD2", 2, 0, true},
		{"CD 2008 Remaster", 0, 0, false},
		{"Album (2CD)", 0, 0, false},
		{"CD 1-2", 0, 0, false},
		{"Disc 1&2", 0, 0, false},
		{"Discography", 0, 0, false},
		{"ABCD2", 0, 0, false},
		{"CD 0", 0, 0, false},
		{"CD 3 of 2", 3, 0, true},
	}
	for _, c := range cases {
		d, tot, ok := domain.DetectDiscMarker(c.in)
		if d != c.disc || tot != c.total || ok != c.ok {
			t.Errorf("%q: got %d/%d %v want %d/%d %v", c.in, d, tot, ok, c.disc, c.total, c.ok)
		}
	}
}

const twoTrack = "PERFORMER \"A\"\nTITLE \"%s\"\nFILE \"a.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 00:03:00\n"

func parse(t *testing.T, cue string) domain.CueSheet {
	t.Helper()
	s, err := domain.ParseCue([]byte(cue))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTagsSingleDiscHasOnlyTrackTotal(t *testing.T) {
	s := parse(t, strings.Replace(twoTrack, "%s", "Album", 1))
	got := s.TagsForTrack(s.Tracks[1])
	if got != (domain.DiscTags{TrackTotal: "2"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestTagsSheetLevelRemDiscAndTotal(t *testing.T) {
	cue := "REM DISCNUMBER 2\nREM TOTALDISCS 3\n" + strings.Replace(twoTrack, "%s", "Album", 1)
	s := parse(t, cue)
	got := s.TagsForTrack(s.Tracks[0])
	if got != (domain.DiscTags{TrackTotal: "2", DiscNumber: "2", DiscTotal: "3"}) {
		t.Fatalf("got %+v", got)
	}
	if s2 := parse(t, "REM DISCNUMBER \"2/4\"\n"+strings.Replace(twoTrack, "%s", "Album", 1)); s2.DiscTotal != 4 || s2.Tracks[0].Disc != 2 {
		t.Fatalf("slash form: total=%d disc=%d", s2.DiscTotal, s2.Tracks[0].Disc)
	}
	if s3 := parse(t, "REM DISCTOTAL 1\nREM DISCNUMBER 2\n"+strings.Replace(twoTrack, "%s", "Album", 1)); s3.DiscTotal != 0 {
		t.Fatalf("total smaller than disc kept: %d", s3.DiscTotal)
	}
}

func TestTagsMultiFileOrderAndPerFileRem(t *testing.T) {
	cue := "TITLE \"Box\"\nFILE \"d1.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 00:03:00\n  TRACK 03 AUDIO\n    INDEX 01 00:06:00\nFILE \"d2.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    INDEX 01 00:03:00\n"
	s := parse(t, cue)
	if got := s.TagsForTrack(s.Tracks[0]); got != (domain.DiscTags{TrackTotal: "3", DiscNumber: "1", DiscTotal: "2"}) {
		t.Fatalf("disc1 %+v", got)
	}
	if got := s.TagsForTrack(s.Tracks[4]); got != (domain.DiscTags{TrackTotal: "2", DiscNumber: "2", DiscTotal: "2"}) {
		t.Fatalf("disc2 %+v", got)
	}
	rem := "TITLE \"Box\"\nREM DISCNUMBER 3\nFILE \"d3.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\nREM DISCNUMBER 4\nFILE \"d4.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n"
	s = parse(t, rem)
	if s.Tracks[0].Disc != 3 || s.Tracks[1].Disc != 4 || s.DiscTotal != 4 {
		t.Fatalf("per-FILE REM: %+v total=%d", s.Tracks, s.DiscTotal)
	}
}

func TestPerTrackFilesAreNotDiscs(t *testing.T) {
	cue := "TITLE \"T\"\nFILE \"01.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\nFILE \"02.wav\" WAVE\n  TRACK 02 AUDIO\n    INDEX 01 00:00:00\n"
	s := parse(t, cue)
	if s.Tracks[0].Disc != 0 || s.Tracks[1].Disc != 0 || s.DiscTotal != 0 {
		t.Fatalf("per-track files got discs: %+v", s.Tracks)
	}
	if got := s.TagsForTrack(s.Tracks[1]); got != (domain.DiscTags{TrackTotal: "2"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestWithDiscHintFromTitleFileAndFolder(t *testing.T) {
	s := parse(t, strings.Replace(twoTrack, "%s", "Album (CD 2 of 2)", 1)).WithDiscHint("/music/x/album.cue")
	if s.Tracks[0].Disc != 2 || s.Files[0].Tracks[1].Disc != 2 || s.DiscTotal != 2 {
		t.Fatalf("title: %+v total=%d", s.Tracks, s.DiscTotal)
	}
	s = parse(t, strings.Replace(twoTrack, "%s", "Album", 1)).WithDiscHint("/music/Artist - Album/CD2/album.cue")
	if s.Tracks[1].Disc != 2 || s.DiscTotal != 0 {
		t.Fatalf("folder: %+v", s.Tracks)
	}
	s = parse(t, strings.Replace(twoTrack, "%s", "Album", 1)).WithDiscHint("/music/a/Album Disc 3.cue")
	if s.Tracks[0].Disc != 3 {
		t.Fatalf("file name: %+v", s.Tracks)
	}
	s = parse(t, strings.Replace(twoTrack, "%s", "Album", 1)).WithDiscHint("/music/Artist - Album (2008)/album.cue")
	if s.Tracks[0].Disc != 0 {
		t.Fatalf("no marker got disc: %+v", s.Tracks)
	}
	// Explicit REM wins over a different marker; a matching marker fills the total.
	s = parse(t, "REM DISCNUMBER 1\n"+strings.Replace(twoTrack, "%s", "Album", 1)).WithDiscHint("/m/CD2/a.cue")
	if s.Tracks[0].Disc != 1 || s.DiscTotal != 0 {
		t.Fatalf("explicit overridden: %+v", s.Tracks)
	}
	s = parse(t, "REM DISCNUMBER 2\n"+strings.Replace(twoTrack, "%s", "Album", 1)).WithDiscHint("/m/CD 2 of 3/a.cue")
	if s.DiscTotal != 3 {
		t.Fatalf("total not filled: %d", s.DiscTotal)
	}
}

func TestFormatCueKeepsDiscNumbers(t *testing.T) {
	s := parse(t, "REM DISCNUMBER 2\nREM TOTALDISCS 3\n"+strings.Replace(twoTrack, "%s", "Album", 1))
	again := parse(t, string(domain.FormatCue(s.FileGroups()[0])))
	if again.Tracks[0].Disc != 2 || again.Tracks[1].Disc != 2 || again.DiscTotal != 3 {
		t.Fatalf("round trip lost discs: %+v total=%d", again.Tracks, again.DiscTotal)
	}
	plain := string(domain.FormatCue(parse(t, strings.Replace(twoTrack, "%s", "Album", 1))))
	if strings.Contains(plain, "DISC") {
		t.Fatalf("single disc sheet got disc REM:\n%s", plain)
	}
}
