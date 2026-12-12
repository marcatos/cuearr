package app_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/adapters/splitter/shntool"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

const embeddedCueText = `REM DATE 2003
PERFORMER "Embedded Artist"
TITLE "Embedded Album"
FILE "original rip name.wav" WAVE
  TRACK 01 AUDIO
    TITLE "First Song"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Second Song"
    INDEX 01 00:02:00
  TRACK 03 AUDIO
    TITLE "Third Song"
    INDEX 01 00:04:00
`

// makeEmbeddedFLAC encodes 6 s of silence to dir/album.flac and embeds the
// sheet as a CUESHEET block ("block") or a CUESHEET Vorbis tag ("tag").
func makeEmbeddedFLAC(t *testing.T, dir, mode, cue string) string {
	t.Helper()
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	work := t.TempDir()
	wav := filepath.Join(work, "src.wav")
	if err := writeSilenceWAV(wav, 6); err != nil {
		t.Fatal(err)
	}
	flacPath := filepath.Join(dir, "album.flac")
	if out, err := exec.Command("flac", "-s", "-f", "-o", flacPath, wav).CombinedOutput(); err != nil {
		t.Fatalf("flac: %v %s", err, out)
	}
	cuePath := filepath.Join(work, "sheet.cue")
	if err := os.WriteFile(cuePath, []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	var args []string
	switch mode {
	case "block":
		args = []string{"--import-cuesheet-from=" + cuePath, "--set-tag=ALBUM=Block Album", "--set-tag=ARTIST=Block Artist", "--set-tag=DATE=1999", flacPath}
	case "tag":
		args = []string{"--set-tag-from-file=CUESHEET=" + cuePath, flacPath}
	default:
		t.Fatalf("mode %q", mode)
	}
	if out, err := exec.Command("metaflac", args...).CombinedOutput(); err != nil {
		t.Fatalf("metaflac %v: %v %s", args, err, out)
	}
	return flacPath
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestE2E_EmbeddedCueScanAndRunJob(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		titles []string
		album  string
	}{
		{"block", []string{"01 - Track 01.flac", "02 - Track 02.flac", "03 - Track 03.flac"}, "Block Album"},
		{"tag", []string{"01 - First Song.flac", "02 - Second Song.flac", "03 - Third Song.flac"}, "Embedded Album"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			requireE2EExecutable(t, "shntool")
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			watch := filepath.Join(t.TempDir(), "Embedded Album")
			if err := os.MkdirAll(watch, 0o755); err != nil {
				t.Fatal(err)
			}
			flacPath := makeEmbeddedFLAC(t, watch, tc.mode, embeddedCueText)
			before := dirNames(t, watch)
			beforeInfo, _ := os.Stat(flacPath)

			dirs, err := app.ScanAllDirs(ctx, []string{filepath.Dir(watch)})
			if err != nil || len(dirs) != 1 || dirs[0] != watch {
				t.Fatalf("watch walk found %v err=%v", dirs, err)
			}

			store := &fakeJobStore{}
			job, created, err := app.ScanDir(ctx, watch, store, "shntool", os.ReadFile, listEntries)
			if err != nil || !created {
				t.Fatalf("scan: created=%v err=%v", created, err)
			}
			if job.CuePath != flacPath || job.ImagePath != flacPath {
				t.Fatalf("job paths cue=%q image=%q", job.CuePath, job.ImagePath)
			}
			again, created, err := app.ScanDir(ctx, watch, store, "shntool", os.ReadFile, listEntries)
			if err != nil || created || again.ID != job.ID {
				t.Fatalf("rescan must dedup: created=%v err=%v", created, err)
			}

			runner := e2eRunner(t)
			runner.Store = store
			finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
			if err != nil || finished.Status != domain.JobCompleted {
				t.Fatalf("run: status=%q err=%v log=%q", finished.Status, err, finished.Log)
			}
			got := dirNames(t, finished.OutDir)
			var tracks []string
			for _, name := range got {
				if strings.HasSuffix(name, ".flac") {
					tracks = append(tracks, name)
				}
			}
			if strings.Join(tracks, "|") != strings.Join(tc.titles, "|") {
				t.Fatalf("tracks=%v want %v", tracks, tc.titles)
			}
			out, err := exec.Command("metaflac", "--show-tag=ALBUM", "--show-tag=TRACKNUMBER", filepath.Join(finished.OutDir, tracks[1])).Output()
			if err != nil || !strings.Contains(string(out), "ALBUM="+tc.album) || !strings.Contains(string(out), "TRACKNUMBER=2") {
				t.Fatalf("tags=%q err=%v", out, err)
			}
			if after := dirNames(t, watch); strings.Join(after, "|") != strings.Join(before, "|") {
				t.Fatalf("watch folder changed: %v -> %v", before, after)
			}
			afterInfo, _ := os.Stat(flacPath)
			if afterInfo.ModTime() != beforeInfo.ModTime() || afterInfo.Size() != beforeInfo.Size() {
				t.Fatal("source FLAC was modified")
			}
		})
	}
}

func TestE2E_EmbeddedCueSidecarWinsAndSingleTrackIgnored(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	flacPath := makeEmbeddedFLAC(t, dir, "tag", embeddedCueText)
	sidecar := strings.ReplaceAll(embeddedCueText, "original rip name.wav", "album.flac")
	if err := os.WriteFile(filepath.Join(dir, "album.cue"), []byte(sidecar), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := app.DetectAlbum(ctx, dir, os.ReadFile, listEntries, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.CuePath != filepath.Join(dir, "album.cue") || plan.ImagePath != flacPath {
		t.Fatalf("sidecar must win: %+v", plan)
	}
	store := &fakeJobStore{}
	if _, created, err := app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries); err != nil || !created {
		t.Fatal(err)
	}
	if _, created, _ := app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries); created {
		t.Fatal("double enqueue with sidecar")
	}

	single := t.TempDir()
	one := "FILE \"x.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"Only\"\n    INDEX 01 00:00:00\n"
	makeEmbeddedFLAC(t, single, "tag", one)
	if _, err := app.DetectAlbum(ctx, single, os.ReadFile, listEntries, nil, nil); !errors.Is(err, domain.ErrImageNotFound) {
		t.Fatalf("single-track FLAC must be ignored, err=%v", err)
	}

	plain := t.TempDir()
	requireE2EExecutable(t, "flac")
	wav := filepath.Join(t.TempDir(), "s.wav")
	_ = writeSilenceWAV(wav, 1)
	if out, err := exec.Command("flac", "-s", "-o", filepath.Join(plain, "song.flac"), wav).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if _, err := app.DetectAlbum(ctx, plain, os.ReadFile, listEntries, nil, nil); !errors.Is(err, domain.ErrImageNotFound) {
		t.Fatalf("plain FLAC must be ignored, err=%v", err)
	}
}

func e2eRunner(t *testing.T) app.JobRunner {
	t.Helper()
	runner := e2eExecRunner{}
	splitter := shntool.New(runner, "shntool")
	if err := splitter.Available(context.Background()); err != nil {
		e2eUnavailable(t, "shntool not usable: %v", err)
	}
	audio := metaflac.New(runner, "metaflac")
	return app.JobRunner{
		Splitter: splitter, Inspector: audio, Tagger: audio,
		WAVInspector: wavduration.New(nil), Preflight: &fakePreflight{},
	}
}
