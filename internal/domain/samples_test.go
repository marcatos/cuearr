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

func TestCDAudio_OnlySixteenBit441Stereo(t *testing.T) {
	if !CDAudio(44100, 16, 2) {
		t.Fatal("cd audio")
	}
	if CDAudio(96000, 24, 2) || CDAudio(48000, 16, 2) || CDAudio(192000, 24, 2) || CDAudio(44100, 16, 1) || CDAudio(44100, 24, 2) {
		t.Fatal("non-cd layout classified as cd")
	}
}
