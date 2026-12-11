package domain

import "testing"

func TestCueIndexSamples_CommonRates(t *testing.T) {
	cases := []struct {
		rate   int
		index  string
		sample int64
	}{
		{44100, "00:00:01", 588},
		{48000, "00:00:01", 640},
		{96000, "00:00:01", 1280},
		{192000, "00:00:01", 2560},
		{96000, "00:01:00", 96000},
		{96000, "30:00:00", 172_800_000},
		{192000, "00:01:00", 192000},
		{48000, "00:01:00", 48000},
		{88200, "00:00:01", 1176},
		{44100, "00:01:00", 44100},
		// 22050 is not a multiple of 75. One frame truncates: 22050/75 = 294.
		{22050, "00:00:01", 294},
	}
	for _, tc := range cases {
		got, err := CueIndexSamples(tc.index, tc.rate)
		if err != nil {
			t.Fatalf("%d %s: %v", tc.rate, tc.index, err)
		}
		if got != tc.sample {
			t.Fatalf("%d %s: got %d want %d", tc.rate, tc.index, got, tc.sample)
		}
	}
}

func TestTrackSampleSpans_TwoTracksAt96k(t *testing.T) {
	sheet := CueSheet{Tracks: []CueTrack{
		{Number: 1, Index01: "00:00:00"},
		{Number: 2, Index01: "00:01:00"},
	}}
	spans, err := TrackSampleSpans(sheet, 96000, 192000)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 2 || spans[0] != (SampleSpan{0, 96000}) || spans[1] != (SampleSpan{96000, 192000}) {
		t.Fatalf("spans=%v", spans)
	}
}

func TestTrackSampleSpans_LastTrackEndsAtEOF(t *testing.T) {
	sheet := CueSheet{Tracks: []CueTrack{
		{Number: 1, Index01: "00:00:00"},
		{Number: 2, Index01: "00:01:00"},
	}}
	spans, err := TrackSampleSpans(sheet, 48000, 120000)
	if err != nil {
		t.Fatal(err)
	}
	if spans[1] != (SampleSpan{Start: 48000, End: 120000}) {
		t.Fatalf("last=%v", spans[1])
	}
}

func TestTrackSampleSpans_PregapKeepAndDrop(t *testing.T) {
	song := CueTrack{Number: 1, Title: "Song", Index00: "00:00:00", Index01: "00:01:00"}
	sheet := CueSheet{
		Tracks: []CueTrack{song},
		Files:  []CueFile{{Name: "a.wav", Tracks: []CueTrack{song}}},
	}
	kept := sheet.WithPregap(PregapKeep).FileGroups()[0]
	spans, err := TrackSampleSpans(kept, 48000, 96000)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 2 || spans[0] != (SampleSpan{0, 48000}) || spans[1] != (SampleSpan{48000, 96000}) {
		t.Fatalf("keep=%v", spans)
	}
	if kept.Tracks[0].Title != "Pregap" || kept.Tracks[0].Index01 != "00:00:00" {
		t.Fatalf("pregap track=%+v", kept.Tracks[0])
	}
	dropped := sheet.WithPregap(PregapDrop).FileGroups()[0]
	spans, err = TrackSampleSpans(dropped, 48000, 96000)
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 1 || spans[0] != (SampleSpan{48000, 96000}) {
		t.Fatalf("drop=%v", spans)
	}
}

func TestTrackSampleSpans_RejectsEmptyTrack(t *testing.T) {
	sheet := CueSheet{Tracks: []CueTrack{
		{Number: 1, Index01: "00:00:00"},
		{Number: 2, Index01: "00:00:00"},
	}}
	if _, err := TrackSampleSpans(sheet, 44100, 44100); err == nil {
		t.Fatal("empty first track was accepted")
	}
}

func TestCDAudio_OnlySixteenBit441Stereo(t *testing.T) {
	if !CDAudio(44100, 16, 2) {
		t.Fatal("cd audio")
	}
	if CDAudio(96000, 24, 2) || CDAudio(48000, 16, 2) || CDAudio(192000, 24, 2) || CDAudio(44100, 16, 1) || CDAudio(44100, 24, 2) {
		t.Fatal("non-cd layout classified as cd")
	}
}
