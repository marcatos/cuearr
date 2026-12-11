package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/flacsplit"
	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestE2E_SampleSplitNonCDRates(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	cases := []struct {
		name     string
		rate     int
		bits     int
		channels int
	}{
		{name: "24-96", rate: 96000, bits: 24, channels: 2},
		{name: "24-192", rate: 192000, bits: 24, channels: 2},
		{name: "16-48", rate: 48000, bits: 16, channels: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertSampleSplit(t, tc.rate, tc.bits, tc.channels)
		})
	}
}

func assertSampleSplit(t *testing.T, rate, bits, channels int) {
	t.Helper()
	album := t.TempDir()
	var wav []byte
	if bits == 24 {
		wav = extensiblePCM(rate, channels, bits, 2)
	} else {
		wav = classicWAV(rate, channels, bits, 2)
	}
	if err := os.WriteFile(filepath.Join(album, "album.wav"), wav, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "PERFORMER \"Cuearr\"\nTITLE \"Rates\"\nFILE \"album.wav\" WAVE\n" +
		"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n" +
		"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:01:00\n"
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "e2e-rate", Fingerprint: "e2e-rate-" + strconv.Itoa(rate),
		CuePath: filepath.Join(album, "album.cue"), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store:          store,
		Splitter:       &fakeSplitter{err: os.ErrInvalid},
		SampleSplitter: flacsplit.New(e2eExecRunner{}, "flac"),
		Inspector:      metaflac.New(e2eExecRunner{}, "metaflac"),
		WAVInspector:   wavduration.New(nil),
		Tagger:         metaflac.New(e2eExecRunner{}, "metaflac"),
		Preflight:      &fakePreflight{},
		ReadFile:       os.ReadFile,
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run: %v log=%q", err, finished.Log)
	}
	if len(finished.OutDir) == 0 {
		t.Fatal("no output dir")
	}
	entries, err := os.ReadDir(finished.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	var tracks []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".flac") {
			tracks = append(tracks, filepath.Join(finished.OutDir, entry.Name()))
		}
	}
	if len(tracks) != 2 {
		t.Fatalf("tracks=%v", tracks)
	}
	for _, track := range tracks {
		samples := metaflacSamples(t, track)
		if samples != int64(rate) {
			t.Fatalf("%s samples=%d want %d", track, samples, rate)
		}
	}
}

func metaflacSamples(t *testing.T, path string) int64 {
	t.Helper()
	out, err := exec.Command("metaflac", "--show-total-samples", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	samples, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

var _ ports.SampleSplitter = flacsplit.New(e2eExecRunner{}, "flac")
