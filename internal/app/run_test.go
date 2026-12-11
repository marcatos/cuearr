package app_test

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type fakeSplitter struct {
	result  ports.SplitResult
	err     error
	outDirs []string
	images  []string
}

type fakePreflight struct {
	err          error
	calls        int
	imagePath    string
	outputParent string
}

type failCompletedUpdateStore struct {
	fakeJobStore
	err    error
	status string
}

func (s *failCompletedUpdateStore) Update(ctx context.Context, job domain.Job) error {
	if job.Status == s.status {
		return s.err
	}
	return s.fakeJobStore.Update(ctx, job)
}

func (f *fakePreflight) Check(_ context.Context, imagePath, outputParent string) error {
	f.calls++
	f.imagePath = imagePath
	f.outputParent = outputParent
	return f.err
}

func (f *fakeSplitter) Name() string { return "fake" }

func (f *fakeSplitter) Available(context.Context) error { return nil }

func (f *fakeSplitter) Split(_ context.Context, plan domain.SplitPlan, outDir string) (ports.SplitResult, error) {
	f.outDirs = append(f.outDirs, outDir)
	f.images = append(f.images, plan.ImagePath)
	if f.err != nil {
		return f.result, f.err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ports.SplitResult{}, err
	}
	result := f.result
	result.OutputFiles = make([]string, 0, len(f.result.OutputFiles))
	for _, output := range f.result.OutputFiles {
		path := filepath.Join(outDir, filepath.Base(output))
		if err := os.WriteFile(path, []byte(filepath.Base(output)), 0o644); err != nil {
			return ports.SplitResult{}, err
		}
		result.OutputFiles = append(result.OutputFiles, path)
	}
	return result, nil
}

var _ ports.Splitter = (*fakeSplitter)(nil)
var _ ports.JobPreflight = (*fakePreflight)(nil)

func TestRunJob_PreflightFailurePreventsSplit(t *testing.T) {
	ctx := context.Background()
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "job-preflight", Fingerprint: "fp-preflight",
		CuePath: "/album/album.cue", ImagePath: "/album/album.flac",
		Status: domain.JobQueued,
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &fakeSplitter{}
	preflight := &fakePreflight{err: app.ErrImageUnstable}
	runner := app.JobRunner{Store: store, Splitter: splitter, Preflight: preflight}
	output := t.TempDir()

	got, err := runner.RunJob(ctx, job, output, false)
	if !errors.Is(err, app.ErrImageUnstable) {
		t.Fatalf("got %v, want ErrImageUnstable", err)
	}
	if got.Status != domain.JobFailed {
		t.Fatalf("status=%q, want failed", got.Status)
	}
	if preflight.calls != 1 {
		t.Fatalf("preflight calls=%d, want 1", preflight.calls)
	}
	if len(splitter.outDirs) != 0 {
		t.Fatalf("split called with %v", splitter.outDirs)
	}
}

func TestRunJob_SuccessMarksCompletedAndLogsFiles(t *testing.T) {
	ctx := context.Background()
	store := &fakeJobStore{}
	root := t.TempDir()
	imageDir := filepath.Join(root, "source")
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(imageDir, "album.flac")
	if err := os.WriteFile(imagePath, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := domain.Job{
		ID:          "job-run-1",
		Fingerprint: "fp-run",
		CuePath:     writeCue(t, twoTrackCue),
		ImagePath:   imagePath,
		Status:      domain.JobQueued,
		Engine:      "fake",
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}

	splitter := &fakeSplitter{
		result: ports.SplitResult{
			OutputFiles: []string{"/out/01.flac", "/out/02.flac"},
			Log:         "splitter stdout",
			Duration:    1500 * time.Millisecond,
		},
	}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		job.ImagePath: {Duration: 6 * time.Second},
		"01.flac":     {Duration: 3 * time.Second},
		"02.flac":     {Duration: 3 * time.Second},
	}}
	tagger := &fakeFLACTagger{}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Inspector: inspector,
		Tagger: tagger, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}

	baseOut := filepath.Join(root, "out")
	got, err := runner.RunJob(ctx, job, baseOut, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.JobCompleted {
		t.Fatalf("status=%q", got.Status)
	}
	if got.Error != "" {
		t.Fatalf("error=%q", got.Error)
	}
	if !strings.Contains(got.Log, "01 - One.flac") || !strings.Contains(got.Log, "02 - Two.flac") {
		t.Fatalf("log=%q", got.Log)
	}
	if got.FinishedAt.IsZero() {
		t.Fatal("expected finished_at")
	}
	if got.FinishedAt.Before(tagger.calledAt) {
		t.Fatalf("finished_at=%v precedes final tag at %v", got.FinishedAt, tagger.calledAt)
	}
	staging := app.StagingDir(baseOut, job.ID)
	if len(splitter.outDirs) != 1 || splitter.outDirs[0] != staging {
		t.Fatalf("split out dirs=%v, want [%q]", splitter.outDirs, staging)
	}
	finalOut := filepath.Join(baseOut, "Artist - Album")
	if got.OutDir != finalOut {
		t.Fatalf("out_dir=%q, want %q", got.OutDir, finalOut)
	}
	for _, name := range []string{"01 - One.flac", "02 - Two.flac"} {
		if _, err := os.Stat(filepath.Join(finalOut, name)); err != nil {
			t.Fatalf("published %q: %v", name, err)
		}
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging remains: %v", err)
	}
	if content, err := os.ReadFile(job.ImagePath); err != nil || string(content) != "original" {
		t.Fatalf("source image changed: content=%q err=%v", content, err)
	}
}

func TestRunJob_UsesWAVInspectorOnlyForWAVSource(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	imagePath := filepath.Join(root, "album.WAV")
	if err := os.WriteFile(imagePath, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := domain.Job{
		ID: "job-wav", Fingerprint: "job-wav",
		CuePath: writeCue(t, oneTrackCue), ImagePath: imagePath, Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	outputInspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		"01.flac": {Duration: 3 * time.Second},
	}}
	wavInspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		imagePath: {Duration: 3 * time.Second},
	}}
	runner := app.JobRunner{
		Store: store, Splitter: &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac"}}},
		Inspector: outputInspector, WAVInspector: wavInspector,
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}

	got, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.JobCompleted {
		t.Fatalf("status=%q, want completed", got.Status)
	}
	if len(wavInspector.calls) != 1 || wavInspector.calls[0] != imagePath {
		t.Fatalf("WAV inspector calls=%v, want [%q]", wavInspector.calls, imagePath)
	}
	if len(outputInspector.calls) != 1 || filepath.Base(outputInspector.calls[0]) != "01.flac" {
		t.Fatalf("output inspector calls=%v, want only 01.flac", outputInspector.calls)
	}
}

func TestRunJob_ImportFailureDoesNotFailCompletedSplit(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	imagePath := filepath.Join(root, "album.flac")
	if err := os.WriteFile(imagePath, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := domain.Job{
		ID: "job-import-fails", Fingerprint: "fp-import-fails",
		CuePath: writeCue(t, oneTrackCue), ImagePath: imagePath, Status: domain.JobQueued,
	}
	store := newImportStore(t, job)
	client := &fakeLidarrClient{err: errors.New("Lidarr rejected import")}
	importer := &app.ImportService{Store: store, Client: client}
	runner := app.JobRunner{
		Store: store, Splitter: &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac"}}},
		Inspector: &fakeFLACInspector{info: map[string]ports.FLACInfo{
			imagePath: {Duration: 3 * time.Second},
			"01.flac": {Duration: 3 * time.Second},
		}},
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
		Importer: importer, Settings: enabledImportSettings,
	}

	got, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false)
	if err != nil {
		t.Fatalf("RunJob error=%v, want split success despite import failure", err)
	}
	if got.Status != domain.JobCompleted || got.ImportStatus != domain.ImportFailed {
		t.Fatalf("status=%q import_status=%q", got.Status, got.ImportStatus)
	}
	stored, err := store.Get(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != domain.JobCompleted || stored.ImportStatus != domain.ImportFailed {
		t.Fatalf("stored status=%q import_status=%q", stored.Status, stored.ImportStatus)
	}
}

func TestRunJob_PublicationIntentFailureDoesNotExposeAlbum(t *testing.T) {
	ctx := context.Background()
	store := &failCompletedUpdateStore{err: errors.New("database unavailable"), status: domain.JobPublishing}
	root := t.TempDir()
	job := domain.Job{
		ID: "job-persist-fail", Fingerprint: "persist-fail",
		CuePath: writeCue(t, oneTrackCue), ImagePath: filepath.Join(root, "album.flac"),
		Status: domain.JobQueued,
	}
	if err := os.WriteFile(job.ImagePath, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac"}}},
		Inspector: &fakeFLACInspector{info: map[string]ports.FLACInfo{
			job.ImagePath: {Duration: 3 * time.Second},
			"01.flac":     {Duration: 3 * time.Second},
		}},
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}
	baseOut := filepath.Join(root, "out")

	got, err := runner.RunJob(ctx, job, baseOut, false)
	if !errors.Is(err, store.err) {
		t.Fatalf("err=%v, want persistence error", err)
	}
	finalOut := filepath.Join(baseOut, job.Fingerprint)
	if _, statErr := os.Stat(finalOut); !os.IsNotExist(statErr) {
		t.Fatalf("album exposed after completed update failed: %v", statErr)
	}
	stored, getErr := store.Get(ctx, job.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if stored.Status != domain.JobFailed {
		t.Fatalf("stored status=%q, want failed; result=%+v", stored.Status, got)
	}
}

func TestRunJob_InPlaceStagesBesideImageAndKeepsOriginals(t *testing.T) {
	ctx := context.Background()
	imageDir := t.TempDir()
	imagePath := filepath.Join(imageDir, "album.flac")
	if err := os.WriteFile(imagePath, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := domain.Job{
		ID: "job-in-place", Fingerprint: "in-place", CuePath: writeCue(t, oneTrackCue),
		ImagePath: imagePath, Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac"}}}
	runner := app.JobRunner{
		Store: store, Splitter: splitter,
		Inspector: &fakeFLACInspector{info: map[string]ports.FLACInfo{
			imagePath: {Duration: 3 * time.Second},
			"01.flac": {Duration: 3 * time.Second},
		}},
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}

	got, err := runner.RunJob(ctx, job, filepath.Join(t.TempDir(), "unused"), true)
	if err != nil {
		t.Fatal(err)
	}
	staging := app.StagingDir(imageDir, job.ID)
	if len(splitter.outDirs) != 1 || splitter.outDirs[0] != staging {
		t.Fatalf("split out dirs=%v, want [%q]", splitter.outDirs, staging)
	}
	finalOut := filepath.Join(imageDir, "Artist - Album")
	if got.OutDir != finalOut {
		t.Fatalf("out_dir=%q, want %q", got.OutDir, finalOut)
	}
	for _, path := range []string{imagePath, filepath.Join(finalOut, "01 - One.flac")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected file %q: %v", path, err)
		}
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging remains: %v", err)
	}
}

func TestRunJob_SplitErrorMarksFailed(t *testing.T) {
	ctx := context.Background()
	store := &fakeJobStore{}
	job := domain.Job{
		ID:          "job-run-2",
		Fingerprint: "fp-run-fail",
		CuePath:     "/album/album.cue",
		ImagePath:   "/album/album.flac",
		Status:      domain.JobQueued,
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}

	splitter := &fakeSplitter{err: errors.New("split blew up")}
	runner := app.JobRunner{Store: store, Splitter: splitter, Preflight: &fakePreflight{}}

	got, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err == nil {
		t.Fatal("expected error")
	}
	if got.Status != domain.JobFailed {
		t.Fatalf("status=%q", got.Status)
	}
	if got.Error == "" {
		t.Fatal("expected error message on job")
	}
}

func TestRunJob_UsesDistinctPerAlbumOutputDirectories(t *testing.T) {
	ctx := context.Background()
	store := &fakeJobStore{}
	output := "01.flac"
	splitter := &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{output}}}
	jobs := []domain.Job{
		{ID: "job-a", Fingerprint: "album-a", CuePath: writeCue(t, oneTrackCue), ImagePath: "/music/a/album.flac", Status: domain.JobQueued},
		{ID: "job-b", Fingerprint: "album-b", CuePath: writeCue(t, oneTrackCue), ImagePath: "/music/b/album.flac", Status: domain.JobQueued},
	}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		jobs[0].ImagePath: {Duration: 3 * time.Second},
		jobs[1].ImagePath: {Duration: 3 * time.Second},
		output:            {Duration: 3 * time.Second},
	}}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Inspector: inspector,
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}
	baseOut := t.TempDir()
	for _, job := range jobs {
		if _, err := store.Create(ctx, job); err != nil {
			t.Fatal(err)
		}
		if _, err := runner.RunJob(ctx, job, baseOut, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(splitter.outDirs) != 2 {
		t.Fatalf("split calls=%d", len(splitter.outDirs))
	}
	if splitter.outDirs[0] == splitter.outDirs[1] {
		t.Fatalf("colliding output dirs: %q", splitter.outDirs[0])
	}
	if splitter.outDirs[0] != app.StagingDir(baseOut, jobs[0].ID) {
		t.Fatalf("first output dir=%q", splitter.outDirs[0])
	}
}

func TestRunJob_EmptySplitOutputMarksFailed(t *testing.T) {
	ctx := context.Background()
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "job-empty", Fingerprint: "fp-empty", CuePath: writeCue(t, oneTrackCue),
		ImagePath: "/album/image.flac", Status: domain.JobQueued,
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: &fakeSplitter{},
		Inspector: &fakeFLACInspector{info: map[string]ports.FLACInfo{
			job.ImagePath: {Duration: 3 * time.Second},
		}},
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}

	baseOut := t.TempDir()
	got, err := runner.RunJob(ctx, job, baseOut, false)
	if err == nil {
		t.Fatal("expected empty output error")
	}
	if got.Status != domain.JobFailed {
		t.Fatalf("status=%q, want failed", got.Status)
	}
	if _, err := os.Stat(app.StagingDir(baseOut, job.ID)); !os.IsNotExist(err) {
		t.Fatalf("staging remains: %v", err)
	}
}

func TestRunJob_VerificationFailureMarksFailed(t *testing.T) {
	tests := []struct {
		name      string
		outputs   []string
		durations map[string]time.Duration
		tagErr    map[string]error
	}{
		{
			name:      "count mismatch",
			outputs:   []string{"01.flac"},
			durations: map[string]time.Duration{"01.flac": 3 * time.Second},
		},
		{
			name:    "duration mismatch",
			outputs: []string{"01.flac", "02.flac"},
			durations: map[string]time.Duration{
				"01.flac": 3200 * time.Millisecond,
				"02.flac": 3 * time.Second,
			},
		},
		{
			name:    "tag error",
			outputs: []string{"01.flac", "02.flac"},
			durations: map[string]time.Duration{
				"01.flac": 3 * time.Second,
				"02.flac": 3 * time.Second,
			},
			tagErr: map[string]error{"02.flac": errors.New("tag failed")},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store := &fakeJobStore{}
			job := domain.Job{
				ID: "job-" + strings.ReplaceAll(tc.name, " ", "-"), Fingerprint: tc.name,
				CuePath: writeCue(t, twoTrackCue), ImagePath: "/album/image.flac",
				Status: domain.JobQueued,
			}
			if _, err := store.Create(ctx, job); err != nil {
				t.Fatal(err)
			}
			info := map[string]ports.FLACInfo{
				job.ImagePath: {Duration: 6 * time.Second},
			}
			for path, duration := range tc.durations {
				info[path] = ports.FLACInfo{Duration: duration}
			}
			runner := app.JobRunner{
				Store:     store,
				Splitter:  &fakeSplitter{result: ports.SplitResult{OutputFiles: tc.outputs}},
				Inspector: &fakeFLACInspector{info: info},
				Tagger:    &fakeFLACTagger{err: tc.tagErr},
				Preflight: &fakePreflight{},
				ReadFile:  os.ReadFile,
			}

			baseOut := t.TempDir()
			got, err := runner.RunJob(ctx, job, baseOut, false)
			if err == nil {
				t.Fatal("expected verification error")
			}
			if got.Status != domain.JobFailed {
				t.Fatalf("status=%q, want failed", got.Status)
			}
			stored, getErr := store.Get(ctx, job.ID)
			if getErr != nil {
				t.Fatal(getErr)
			}
			if stored.Status != domain.JobFailed || stored.Error == "" {
				t.Fatalf("stored job status=%q error=%q", stored.Status, stored.Error)
			}
			if entries, readErr := os.ReadDir(got.OutDir); readErr == nil && len(entries) != 0 {
				t.Fatalf("final output contains files after failure: %v", entries)
			} else if readErr != nil && !os.IsNotExist(readErr) {
				t.Fatalf("read final output: %v", readErr)
			}
			if _, statErr := os.Stat(app.StagingDir(baseOut, job.ID)); !os.IsNotExist(statErr) {
				t.Fatalf("staging remains: %v", statErr)
			}
		})
	}
}

func TestRunJob_SplitsEveryFileInTheCue(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"disc1.flac", "disc2.flac"} {
		if err := os.WriteFile(filepath.Join(album, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cue := `PERFORMER "Ada Lovelace"
TITLE "Notes"
FILE "disc1.flac" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
FILE "disc2.flac" WAVE
  TRACK 01 AUDIO
    TITLE "Two"
    INDEX 01 00:00:00
`
	job := domain.Job{
		ID: "job-multi", Fingerprint: "fp-multi",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "disc1.flac"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &sequenceSplitter{outputs: [][]string{{"d1.flac"}, {"d2.flac"}}}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		"disc1.flac": {Duration: 3 * time.Second},
		"disc2.flac": {Duration: 3 * time.Second},
		"d1.flac":    {Duration: 3 * time.Second},
		"d2.flac":    {Duration: 3 * time.Second},
	}}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Inspector: inspector,
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
	}
	got, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.JobCompleted {
		t.Fatalf("status=%q error=%q", got.Status, got.Error)
	}
	if len(splitter.plans) != 2 {
		t.Fatalf("splits=%d", len(splitter.plans))
	}
	if filepath.Base(splitter.plans[0].ImagePath) != "disc1.flac" || filepath.Base(splitter.plans[1].ImagePath) != "disc2.flac" {
		t.Fatalf("images=%s %s", splitter.plans[0].ImagePath, splitter.plans[1].ImagePath)
	}
	entries, err := os.ReadDir(got.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".flac") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "1-01 - One.flac,2-01 - Two.flac" {
		t.Fatalf("files=%v", names)
	}
}

func TestRunJob_RewritesExtensibleWAV(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	wav := extensiblePCM(44100, 2, 16, 2)
	if err := os.WriteFile(filepath.Join(album, "album.wav"), wav, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := `PERFORMER "Ada Lovelace"
TITLE "Hi Res"
FILE "album.wav" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two"
    INDEX 01 00:01:00
`
	job := domain.Job{
		ID: "job-wav", Fingerprint: "fp-wav",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac", "02.flac"}}}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		"01.flac": {Duration: time.Second},
		"02.flac": {Duration: time.Second},
	}}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Transcoder: writeEncoder{},
		Inspector: inspector, WAVInspector: wavduration.New(nil),
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{},
		ReadFile: os.ReadFile,
	}
	if _, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false); err != nil {
		t.Fatal(err)
	}
	if len(splitter.images) != 1 || !strings.HasSuffix(splitter.images[0], "decoded-album.wav") {
		t.Fatalf("image=%v", splitter.images)
	}
	if _, statErr := os.Stat(app.StagingDir(filepath.Join(root, "out"), job.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("decoded staging remains: %v", statErr)
	}
}

func TestRunJob_SplitsClassicWAVWithoutTranscode(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "album.wav"), classicWAV(44100, 2, 16, 6), 0o644); err != nil {
		t.Fatal(err)
	}
	cue := `PERFORMER "Ada Lovelace"
TITLE "Classic"
FILE "album.wav" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two"
    INDEX 01 00:03:00
`
	job := domain.Job{
		ID: "job-pcm", Fingerprint: "fp-pcm",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac", "02.flac"}}}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		"01.flac": {Duration: 3 * time.Second},
		"02.flac": {Duration: 3 * time.Second},
	}}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Transcoder: writeEncoder{},
		Inspector: inspector, WAVInspector: wavduration.New(nil),
		Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{},
		ReadFile: os.ReadFile,
	}
	if _, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false); err != nil {
		t.Fatal(err)
	}
	if len(splitter.images) != 1 || !strings.HasSuffix(splitter.images[0], "album.wav") {
		t.Fatalf("image=%v", splitter.images)
	}
}

func TestRunJob_Splits96kBySamples(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "album.wav"), classicWAV(96000, 2, 16, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	cue := `PERFORMER "Ada Lovelace"
TITLE "Hi Rate"
FILE "album.wav" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two"
    INDEX 01 00:01:00
`
	job := domain.Job{
		ID: "job-96", Fingerprint: "fp-96",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	shn := &fakeSplitter{err: errors.New("shntool must not cut non-cd audio")}
	samples := &fakeSampleSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac", "02.flac"}}}
	runner := app.JobRunner{
		Store: store, Splitter: shn, SampleSplitter: samples,
		Inspector: &fakeFLACInspector{info: map[string]ports.FLACInfo{
			"01.flac": {Duration: time.Second, TotalSamples: 96000},
			"02.flac": {Duration: time.Second, TotalSamples: 96000},
		}},
		WAVInspector: wavduration.New(nil),
		Tagger:       &fakeFLACTagger{},
		Preflight:    &fakePreflight{},
		ReadFile:     os.ReadFile,
	}
	if _, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false); err != nil {
		t.Fatal(err)
	}
	if len(shn.images) != 0 {
		t.Fatalf("shntool ran: %v", shn.images)
	}
	if len(samples.spans) != 1 || len(samples.spans[0]) != 2 {
		t.Fatalf("spans=%v", samples.spans)
	}
	if samples.spans[0][0] != (domain.SampleSpan{Start: 0, End: 96000}) || samples.spans[0][1] != (domain.SampleSpan{Start: 96000, End: 192000}) {
		t.Fatalf("spans=%v", samples.spans[0])
	}
}

type fakeSampleSplitter struct {
	result ports.SplitResult
	spans  [][]domain.SampleSpan
}

func (f *fakeSampleSplitter) SplitSamples(_ context.Context, _ string, spans []domain.SampleSpan, outDir string) (ports.SplitResult, error) {
	f.spans = append(f.spans, append([]domain.SampleSpan(nil), spans...))
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ports.SplitResult{}, err
	}
	result := f.result
	result.OutputFiles = make([]string, 0, len(f.result.OutputFiles))
	for _, output := range f.result.OutputFiles {
		path := filepath.Join(outDir, filepath.Base(output))
		if err := os.WriteFile(path, []byte(filepath.Base(output)), 0o644); err != nil {
			return ports.SplitResult{}, err
		}
		result.OutputFiles = append(result.OutputFiles, path)
	}
	return result, nil
}

func classicWAV(sampleRate, channels, bits, seconds int) []byte {
	block := channels * bits / 8
	dataSize := sampleRate * block * seconds
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*block))
	binary.LittleEndian.PutUint16(buf[32:34], uint16(block))
	binary.LittleEndian.PutUint16(buf[34:36], uint16(bits))
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	return buf
}

func extensiblePCM(sampleRate, channels, bits, seconds int) []byte {
	block := channels * bits / 8
	dataSize := sampleRate * block * seconds
	fmtChunk := make([]byte, 40)
	binary.LittleEndian.PutUint16(fmtChunk[0:2], 0xFFFE)
	binary.LittleEndian.PutUint16(fmtChunk[2:4], uint16(channels))
	binary.LittleEndian.PutUint32(fmtChunk[4:8], uint32(sampleRate))
	binary.LittleEndian.PutUint32(fmtChunk[8:12], uint32(sampleRate*block))
	binary.LittleEndian.PutUint16(fmtChunk[12:14], uint16(block))
	binary.LittleEndian.PutUint16(fmtChunk[14:16], uint16(bits))
	binary.LittleEndian.PutUint16(fmtChunk[16:18], 22)
	binary.LittleEndian.PutUint16(fmtChunk[18:20], uint16(bits))
	if channels > 0 && channels < 32 {
		binary.LittleEndian.PutUint32(fmtChunk[20:24], uint32((1<<uint(channels))-1))
	}
	copy(fmtChunk[24:], []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x00, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71})
	bodyLen := 4 + 8 + len(fmtChunk) + 8 + dataSize
	buf := make([]byte, 8+bodyLen)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(bodyLen))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], uint32(len(fmtChunk)))
	copy(buf[20:], fmtChunk)
	dataAt := 20 + len(fmtChunk)
	copy(buf[dataAt:dataAt+4], "data")
	binary.LittleEndian.PutUint32(buf[dataAt+4:dataAt+8], uint32(dataSize))
	return buf
}

func TestRunJob_RemovesTranscodedSourceAfterPublish(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	cue := `PERFORMER "Ada Lovelace"
TITLE "Packed"
FILE "album.ape" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two"
    INDEX 01 00:03:00
`
	job := domain.Job{
		ID: "job-ape", Fingerprint: "fp-ape",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "album.ape"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &fakeSplitter{result: ports.SplitResult{OutputFiles: []string{"01.flac", "02.flac"}}}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		"decoded-album.flac": {Duration: 6 * time.Second},
		"01.flac":            {Duration: 3 * time.Second},
		"02.flac":            {Duration: 3 * time.Second},
	}}
	baseOut := filepath.Join(root, "out")
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Transcoder: writeEncoder{},
		Inspector: inspector, Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{},
		ReadFile: os.ReadFile,
	}
	got, err := runner.RunJob(ctx, job, baseOut, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(app.StagingDir(baseOut, job.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("decoded staging remains: %v", statErr)
	}
	entries, err := os.ReadDir(got.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "decoded-") {
			t.Fatalf("published the temporary decode: %s", entry.Name())
		}
	}
}

func TestRunJob_EncodesSingleTrackImages(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	cue := `PERFORMER "Ada Lovelace"
TITLE "Singles"
FILE "disc1.flac" WAVE
  TRACK 01 AUDIO
    TITLE "Only One"
    INDEX 01 00:00:00
FILE "disc2.flac" WAVE
  TRACK 01 AUDIO
    TITLE "Only Two"
    INDEX 01 00:00:00
`
	job := domain.Job{
		ID: "job-single", Fingerprint: "fp-single",
		CuePath: writeCueIn(t, album, cue), ImagePath: filepath.Join(album, "disc1.flac"),
		Status: domain.JobQueued,
	}
	store := &fakeJobStore{}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	splitter := &fakeSplitter{}
	inspector := &fakeFLACInspector{info: map[string]ports.FLACInfo{
		"disc1.flac":   {Duration: 3 * time.Second},
		"disc2.flac":   {Duration: 3 * time.Second},
		"encoded.flac": {Duration: 3 * time.Second},
	}}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Encoder: writeEncoder{},
		Inspector: inspector, Tagger: &fakeFLACTagger{}, Preflight: &fakePreflight{},
		ReadFile: os.ReadFile,
	}
	got, err := runner.RunJob(ctx, job, filepath.Join(root, "out"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(splitter.outDirs) != 0 {
		t.Fatalf("shntool was called: %v", splitter.outDirs)
	}
	entries, err := os.ReadDir(got.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".flac") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "1-01 - Only One.flac,2-01 - Only Two.flac" {
		t.Fatalf("files=%v", names)
	}
}

type writeEncoder struct{}

func (writeEncoder) EncodeFLAC(_ context.Context, _, dest string) error {
	return os.WriteFile(dest, []byte("flac"), 0o644)
}

func (e writeEncoder) ToFLAC(ctx context.Context, source, dest string) error {
	return e.EncodeFLAC(ctx, source, dest)
}

type sequenceSplitter struct {
	outputs [][]string
	plans   []domain.SplitPlan
}

func (s *sequenceSplitter) Name() string { return "fake" }

func (s *sequenceSplitter) Available(context.Context) error { return nil }

func (s *sequenceSplitter) Split(_ context.Context, plan domain.SplitPlan, outDir string) (ports.SplitResult, error) {
	s.plans = append(s.plans, plan)
	names := s.outputs[len(s.plans)-1]
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ports.SplitResult{}, err
	}
	files := make([]string, 0, len(names))
	for _, name := range names {
		path := filepath.Join(outDir, name)
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			return ports.SplitResult{}, err
		}
		files = append(files, path)
	}
	return ports.SplitResult{OutputFiles: files, Log: "split " + filepath.Base(plan.ImagePath)}, nil
}

func writeCueIn(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "album.cue")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const oneTrackCue = `PERFORMER "Artist"
TITLE "Album"
FILE "image.flac" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
`
