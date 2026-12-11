package domain

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

// Corpus policy conformance: one test per documented class in
// docs/corpus-policies.md that is not already covered elsewhere.

const corpusSheet = "PERFORMER \"Artist\"\nTITLE \"Café 東京\"\nFILE \"album.flac\" WAVE\n" +
	"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n" +
	"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:10:00\n"

func utf16Bytes(text string, bigEndian bool) []byte {
	out := []byte{0xFF, 0xFE}
	if bigEndian {
		out = []byte{0xFE, 0xFF}
	}
	for _, u := range utf16.Encode([]rune(text)) {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

func TestCorpusPolicy_UTF16WithBOMIsAccepted(t *testing.T) {
	for _, tc := range []struct {
		name  string
		big   bool
		label string
	}{{"le", false, "utf-16le-bom"}, {"be", true, "utf-16be-bom"}} {
		t.Run(tc.name, func(t *testing.T) {
			raw := utf16Bytes(corpusSheet, tc.big)
			if _, label := DecodeCueBytes(raw); label != tc.label {
				t.Fatalf("label=%s", label)
			}
			sheet, err := ParseCue(raw)
			if err != nil {
				t.Fatal(err)
			}
			if sheet.Title != "Café 東京" || sheet.File != "album.flac" || len(sheet.Tracks) != 2 || sheet.Tracks[1].Index01 != "00:10:00" {
				t.Fatalf("sheet=%+v", sheet)
			}
		})
	}
}

func TestCorpusPolicy_UTF16WithoutBOMIsRejected(t *testing.T) {
	raw := utf16Bytes(corpusSheet, false)[2:]
	_, err := ParseCue(raw)
	if !errors.Is(err, ErrCueNULBytes) {
		t.Fatalf("err=%v", err)
	}
}

func TestCorpusPolicy_DataTrackIsRejected(t *testing.T) {
	raw := corpusSheet + "  TRACK 03 MODE1/2352\n    INDEX 01 00:20:00\n"
	_, err := ParseCue([]byte(raw))
	if !errors.Is(err, ErrCueDataTrack) || !strings.Contains(err.Error(), "track 3 is MODE1/2352") {
		t.Fatalf("err=%v", err)
	}
}

func TestCorpusPolicy_TrackTypeIsCaseInsensitive(t *testing.T) {
	raw := strings.Replace(corpusSheet, "TRACK 01 AUDIO", "TRACK 01 audio", 1)
	if _, err := ParseCue([]byte(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestCorpusPolicy_PregapPostgapAndExtraIndexesAreIgnored(t *testing.T) {
	raw := "PERFORMER \"A\"\nTITLE \"B\"\nCATALOG 0000000000000\nFILE \"album.flac\" WAVE\n" +
		"  TRACK 01 AUDIO\n    FLAGS DCP\n    ISRC USXXX0000001\n    PREGAP 00:02:00\n    INDEX 01 00:00:00\n    INDEX 02 00:05:00\n    POSTGAP 00:01:00\n" +
		"  TRACK 02 AUDIO\n    INDEX 01 00:10:00\n"
	sheet, err := ParseCue([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.Tracks) != 2 || sheet.Tracks[0].Index01 != "00:00:00" || sheet.Tracks[0].Index00 != "" {
		t.Fatalf("tracks=%+v", sheet.Tracks)
	}
	// PREGAP silence is not in the image, so keep mode adds no track 0.
	if got := sheet.WithPregap(PregapKeep); len(got.Tracks) != 2 {
		t.Fatalf("keep tracks=%+v", got.Tracks)
	}
}

// Inter-track gaps (INDEX 00 on track 2+) stay at the end of the previous
// track ("gaps appended"): every cut is at INDEX 01.
func TestCorpusPolicy_InterTrackGapIsAppendedToPreviousTrack(t *testing.T) {
	raw := "PERFORMER \"A\"\nTITLE \"B\"\nFILE \"album.wav\" WAVE\n" +
		"  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n" +
		"  TRACK 02 AUDIO\n    INDEX 00 00:08:00\n    INDEX 01 00:10:00\n"
	sheet, err := ParseCue([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	spans, err := TrackSampleSpans(sheet, 48000, 48000*20)
	if err != nil {
		t.Fatal(err)
	}
	if spans[0] != (SampleSpan{Start: 0, End: 480000}) || spans[1] != (SampleSpan{Start: 480000, End: 960000}) {
		t.Fatalf("spans=%v", spans)
	}
	if strings.Contains(string(FormatCue(sheet)), "INDEX 00") {
		t.Fatal("shntool sheet must cut at INDEX 01 only")
	}
	if got := sheet.WithPregap(PregapKeep); len(got.Tracks) != 2 {
		t.Fatalf("an inter-track gap is not a track 0: %+v", got.Tracks)
	}
}

func TestCorpusPolicy_InvalidDiscNumberIsRejected(t *testing.T) {
	raw := "REM DISCNUMBER zero\n" + corpusSheet
	if _, err := ParseCue([]byte(raw)); err == nil || !strings.Contains(err.Error(), "DISCNUMBER") {
		t.Fatalf("err=%v", err)
	}
}
