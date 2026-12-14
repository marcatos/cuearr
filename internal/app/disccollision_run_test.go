package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// Disc 2 of a 2-disc set in a sibling CD2/ folder must not join (or replace)
// disc 1 of a 3-disc set that another job already published into the same
// "Artist - Album (Year)" folder: the job fails before the split.
func TestRunJob_SiblingDiscOfOtherBoxSetDoesNotTouchPublishedDisc(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	final := filepath.Join(out, "Cuearr - Double (2020)")
	if err := os.MkdirAll(final, 0o755); err != nil {
		t.Fatal(err)
	}
	disc1 := filepath.Join(final, "1-01 - Song.flac")
	if err := os.WriteFile(disc1, []byte("disc one"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `{"job_id":"job-cd1","files":["1-01 - Song.flac"],"disc_total":3}`
	if err := os.WriteFile(filepath.Join(final, ".cuearr-publication.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	album := filepath.Join(t.TempDir(), "CD2")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "album.wav"), classicWAV(48000, 1, 16, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "REM DATE 2020\nPERFORMER \"Cuearr\"\nTITLE \"Double\"\nREM DISCNUMBER 2\nREM TOTALDISCS 2\nFILE \"album.wav\" WAVE\n" +
		"  TRACK 01 AUDIO\n    TITLE \"Song\"\n    INDEX 01 00:00:00\n"
	job := domain.Job{
		ID: "job-cd2", Fingerprint: "fp-cd2",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	samples := &fakeSampleSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac"}}}
	runner := app.JobRunner{
		Store: store, Splitter: &fakeSplitter{err: os.ErrInvalid}, SampleSplitter: samples,
		Inspector:    &fakeFLACInspector{info: map[string]ports.FLACInfo{}},
		WAVInspector: wavduration.New(nil),
		Tagger:       &fakeFLACTagger{},
		Preflight:    &fakePreflight{},
		ReadFile:     os.ReadFile,
	}
	got, err := runner.RunJob(ctx, job, out, false)
	if !errors.Is(err, app.ErrDiscCollision) {
		t.Fatalf("err=%v", err)
	}
	if got.Status != domain.JobFailed {
		t.Fatalf("status=%s", got.Status)
	}
	if len(samples.spans) != 0 {
		t.Fatal("split must not start")
	}
	if data, err := os.ReadFile(disc1); err != nil || string(data) != "disc one" {
		t.Fatalf("disc 1 was touched: %q %v", data, err)
	}
}
