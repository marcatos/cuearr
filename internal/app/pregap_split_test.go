package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestRunJob_PregapDropOmitsTheGap(t *testing.T) {
	spans := pregapSpans(t, domain.PregapDrop)
	if len(spans) != 1 || spans[0] != (domain.SampleSpan{Start: 48000, End: 96000}) {
		t.Fatalf("drop spans=%v", spans)
	}
}

func TestRunJob_PregapKeepStartsAtZero(t *testing.T) {
	spans := pregapSpans(t, domain.PregapKeep)
	if len(spans) != 2 || spans[0] != (domain.SampleSpan{Start: 0, End: 48000}) || spans[1] != (domain.SampleSpan{Start: 48000, End: 96000}) {
		t.Fatalf("keep spans=%v", spans)
	}
}

func pregapSpans(t *testing.T, mode string) []domain.SampleSpan {
	t.Helper()
	ctx := context.Background()
	album := t.TempDir()
	if err := os.WriteFile(filepath.Join(album, "album.wav"), classicWAV(48000, 1, 16, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "PERFORMER \"Cuearr\"\nTITLE \"Gap\"\nFILE \"album.wav\" WAVE\n" +
		"  TRACK 01 AUDIO\n    TITLE \"Song\"\n    INDEX 00 00:00:00\n    INDEX 01 00:01:00\n"
	job := domain.Job{
		ID: "job-gap", Fingerprint: "fp-gap-" + mode,
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	samples := &fakeSampleSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac"}}}
	if mode == domain.PregapKeep {
		samples.result.OutputFiles = []string{"00.flac", "01.flac"}
	}
	info := map[string]ports.FLACInfo{
		"00.flac": {Duration: time.Second, TotalSamples: 48000},
		"01.flac": {Duration: time.Second, TotalSamples: 48000},
	}
	runner := app.JobRunner{
		Store: store, Splitter: &fakeSplitter{err: os.ErrInvalid}, SampleSplitter: samples,
		Inspector:    &fakeFLACInspector{info: info},
		WAVInspector: wavduration.New(nil),
		Tagger:       &fakeFLACTagger{},
		Preflight:    &fakePreflight{},
		ReadFile:     os.ReadFile,
		Settings:     func() domain.Settings { return domain.Settings{Pregap: mode} },
	}
	if _, err := runner.RunJob(ctx, job, t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	if len(samples.spans) != 1 {
		t.Fatalf("calls=%d", len(samples.spans))
	}
	return samples.spans[0]
}
