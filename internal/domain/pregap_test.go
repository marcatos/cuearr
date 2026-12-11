package domain

import (
	"testing"
	"time"
)

func TestWithPregapDropsByDefault(t *testing.T) {
	sheet := CueSheet{Tracks: []CueTrack{{Number: 1, Index01: "00:02:00"}}}
	got := sheet.WithPregap(PregapDrop)
	if len(got.Tracks) != 1 || got.Tracks[0].Number != 1 {
		t.Fatalf("tracks=%+v", got.Tracks)
	}
}

func TestWithPregapKeepsHiddenTrackWhenAudioPrecedesIndex01(t *testing.T) {
	sheet := CueSheet{
		Performer: "Ada",
		Files:     []CueFile{{Name: "album.flac", Tracks: []CueTrack{{Number: 1, Title: "Song", Index00: "00:00:00", Index01: "00:02:00"}}}},
		Tracks:    []CueTrack{{Number: 1, Title: "Song", Index00: "00:00:00", Index01: "00:02:00"}},
	}
	got := sheet.WithPregap(PregapKeep)
	if len(got.Tracks) != 2 || got.Tracks[0].Number != 0 || got.Tracks[0].Title != "Pregap" || got.Tracks[0].Index01 != "00:00:00" {
		t.Fatalf("tracks=%+v", got.Tracks)
	}
	if got.Tracks[1].Index01 != "00:02:00" {
		t.Fatalf("first real track moved: %+v", got.Tracks[1])
	}
	if len(got.Files) != 1 || len(got.Files[0].Tracks) != 2 || got.Files[0].Tracks[0].Number != 0 {
		t.Fatalf("file tracks=%+v", got.Files)
	}
	durs, err := ExpectedTrackDurations(got, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(durs) != 2 || durs[0] != 2*time.Second || durs[1] != 3*time.Second {
		t.Fatalf("durs=%v", durs)
	}
}

func TestWithPregapKeepsNothingWhenTrackStartsAtZero(t *testing.T) {
	sheet := CueSheet{Tracks: []CueTrack{{Number: 1, Index01: "00:00:00"}}}
	got := sheet.WithPregap(PregapKeep)
	if len(got.Tracks) != 1 {
		t.Fatalf("tracks=%d", len(got.Tracks))
	}
}

func TestNeedsTranscode(t *testing.T) {
	if !NeedsTranscode("album.ape") || !NeedsTranscode("album.WV") || NeedsTranscode("album.flac") || NeedsTranscode("album.wav") {
		t.Fatal("transcode classification")
	}
}

func TestShntoolCutsWAV(t *testing.T) {
	if !ShntoolCutsWAV(1, 16) || !ShntoolCutsWAV(1, 24) || !ShntoolCutsWAV(1, 8) {
		t.Fatal("classic PCM should be cut directly")
	}
	if ShntoolCutsWAV(0xFFFE, 24) || ShntoolCutsWAV(1, 32) || ShntoolCutsWAV(3, 32) {
		t.Fatal("extensible and non 8/16/24 PCM should be decoded first")
	}
}
