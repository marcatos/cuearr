// Package soak is the longevity harness for the v1.0 gate (#39). It pushes
// synthetic image+CUE albums through the real pipeline (scan, split, verify,
// publish) on a real SQLite store, simulates crashes and restarts, takes hot
// backups and restores them, and samples goroutines, heap, open file
// descriptors and database size so leaks show up as drift.
//
// The normal test suite runs a short fast mode; scripts/soak.sh runs it for
// hours or days (see docs/soak.md).
package soak

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/ffmpeg"
	"github.com/marcatos/cuearr/internal/adapters/audio/flacsplit"
	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/pcm"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	fsadapter "github.com/marcatos/cuearr/internal/adapters/fs"
	"github.com/marcatos/cuearr/internal/adapters/splitter/shntool"
	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/corpus"
	"github.com/marcatos/cuearr/internal/domain"
)

// Tools are the binaries the harness needs in PATH.
var Tools = []string{"shntool", "flac", "metaflac", "ffmpeg"}

type Config struct {
	// Dir holds the watch folder, output, database and backups.
	Dir string
	// Duration stops the run after this long. Zero means MaxIterations only.
	Duration time.Duration
	// MaxIterations stops the run after this many albums. Zero means Duration only.
	MaxIterations int
	// RestartEvery simulates a crash mid-job and a restart every N albums.
	RestartEvery int
	// BackupEvery takes a hot backup and restores it every N albums.
	BackupEvery int
	// SampleEvery records resource usage every N albums.
	SampleEvery int
	// Logf receives one line per sample. Optional.
	Logf func(format string, args ...any)
}

type Sample struct {
	Iteration  int
	Elapsed    time.Duration
	Goroutines int
	HeapAlloc  uint64
	OpenFDs    int // -1 where /proc/self/fd is unavailable
	DBBytes    int64
	Jobs       int
}

type Report struct {
	Started           time.Time
	Elapsed           time.Duration
	Iterations        int
	Completed         int
	Failures          int
	FalseCompleted    int
	DamagedOriginals  int
	StuckAfterRestart int
	Restarts          int
	Backups           int
	Samples           []Sample
	Errors            []string
}

// Drift limits between the first and the last sample. Steady state means
// goroutines and descriptors return to the same level after every album.
const (
	MaxGoroutineDrift = 10
	MaxFDDrift        = 10
	// MaxHeapGrowth bounds live heap after GC: the queue grows by one row per
	// album, so the heap may grow, but not without limit.
	MaxHeapGrowth = 64 << 20
)

// GateError applies the soak acceptance from #39: zero false completed, zero
// damaged originals, zero stuck running/publishing jobs after restarts, no
// failed albums, and no resource drift.
func (r Report) GateError() error {
	var errs []error
	if r.Iterations == 0 {
		errs = append(errs, errors.New("no albums processed"))
	}
	if r.FalseCompleted > 0 {
		errs = append(errs, fmt.Errorf("%d false completed", r.FalseCompleted))
	}
	if r.DamagedOriginals > 0 {
		errs = append(errs, fmt.Errorf("%d damaged originals", r.DamagedOriginals))
	}
	if r.StuckAfterRestart > 0 {
		errs = append(errs, fmt.Errorf("%d jobs stuck running/publishing after restart", r.StuckAfterRestart))
	}
	if r.Failures > 0 {
		errs = append(errs, fmt.Errorf("%d albums failed: %s", r.Failures, strings.Join(r.Errors, "; ")))
	}
	if len(r.Samples) >= 2 {
		first, last := r.Samples[0], r.Samples[len(r.Samples)-1]
		if d := last.Goroutines - first.Goroutines; d > MaxGoroutineDrift {
			errs = append(errs, fmt.Errorf("goroutines grew by %d (%d -> %d)", d, first.Goroutines, last.Goroutines))
		}
		if first.OpenFDs >= 0 && last.OpenFDs-first.OpenFDs > MaxFDDrift {
			errs = append(errs, fmt.Errorf("open fds grew by %d (%d -> %d)", last.OpenFDs-first.OpenFDs, first.OpenFDs, last.OpenFDs))
		}
		if last.HeapAlloc > first.HeapAlloc+MaxHeapGrowth {
			errs = append(errs, fmt.Errorf("heap grew from %d to %d bytes", first.HeapAlloc, last.HeapAlloc))
		}
	}
	return errors.Join(errs...)
}

// Markdown renders the soak report recorded for a v1.* release.
func (r Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Cuearr soak report\n\n")
	fmt.Fprintf(&b, "- Started: %s\n- Duration: %s\n- Albums: %d (completed %d, failed %d)\n", r.Started.UTC().Format(time.RFC3339), r.Elapsed.Round(time.Second), r.Iterations, r.Completed, r.Failures)
	fmt.Fprintf(&b, "- Restarts: %d · hot backups + restores: %d\n", r.Restarts, r.Backups)
	fmt.Fprintf(&b, "- False completed: %d · damaged originals: %d · stuck after restart: %d\n", r.FalseCompleted, r.DamagedOriginals, r.StuckAfterRestart)
	if err := r.GateError(); err != nil {
		fmt.Fprintf(&b, "- **Gate: FAIL** — %v\n", err)
	} else {
		fmt.Fprintf(&b, "- **Gate: PASS**\n")
	}
	fmt.Fprintf(&b, "\n| Album | Elapsed | Goroutines | Heap (KiB) | Open FDs | DB (KiB) | Jobs |\n|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, s := range thin(r.Samples, 50) {
		fmt.Fprintf(&b, "| %d | %s | %d | %d | %d | %d | %d |\n", s.Iteration, s.Elapsed.Round(time.Second), s.Goroutines, s.HeapAlloc>>10, s.OpenFDs, s.DBBytes>>10, s.Jobs)
	}
	return b.String()
}

func thin(samples []Sample, max int) []Sample {
	if len(samples) <= max {
		return samples
	}
	out := make([]Sample, 0, max)
	step := float64(len(samples)-1) / float64(max-1)
	for i := 0; i < max; i++ {
		out = append(out, samples[int(float64(i)*step+0.5)])
	}
	return out
}

type harness struct {
	cfg   Config
	db    string
	watch string
	out   string
	store *sqlite.Store
	rep   *Report
	start time.Time
}

// Run processes albums until ctx ends, Duration passes or MaxIterations is
// reached. The returned error is a harness failure (cannot open the store,
// cannot write fixtures); album outcomes are counted in the report.
func Run(ctx context.Context, cfg Config) (Report, error) {
	if cfg.Duration <= 0 && cfg.MaxIterations <= 0 {
		return Report{}, errors.New("soak: set Duration or MaxIterations")
	}
	if cfg.RestartEvery <= 0 {
		cfg.RestartEvery = 10
	}
	if cfg.BackupEvery <= 0 {
		cfg.BackupEvery = 25
	}
	if cfg.SampleEvery <= 0 {
		cfg.SampleEvery = 10
	}
	h := &harness{cfg: cfg, db: filepath.Join(cfg.Dir, "data", "cuearr.db"), watch: filepath.Join(cfg.Dir, "watch"), out: filepath.Join(cfg.Dir, "out"), start: time.Now()}
	rep := Report{Started: h.start}
	h.rep = &rep
	for _, d := range []string{filepath.Dir(h.db), h.watch, h.out, filepath.Join(cfg.Dir, "backups")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return rep, err
		}
	}
	if err := h.open(); err != nil {
		return rep, err
	}
	defer func() { _ = h.store.Close() }()
	h.sample(0)
	for i := 1; ; i++ {
		if ctx.Err() != nil || (cfg.MaxIterations > 0 && i > cfg.MaxIterations) || (cfg.Duration > 0 && time.Since(h.start) >= cfg.Duration) {
			break
		}
		if err := h.album(ctx, i); err != nil {
			return rep, err
		}
		rep.Iterations = i
		if i%cfg.BackupEvery == 0 {
			if err := h.backupRestore(ctx, i); err != nil {
				rep.Failures++
				rep.Errors = append(rep.Errors, fmt.Sprintf("album %d backup/restore: %v", i, err))
			}
		}
		if i%cfg.SampleEvery == 0 {
			h.sample(i)
		}
	}
	rep.Elapsed = time.Since(h.start)
	return rep, nil
}

func (h *harness) open() error {
	store, err := sqlite.Open(h.db)
	if err != nil {
		return fmt.Errorf("soak: open store: %w", err)
	}
	h.store = store
	return nil
}

// restart closes the store the way a killed container leaves it and runs the
// startup recovery, then checks nothing is left running or publishing.
func (h *harness) restart(ctx context.Context) error {
	if err := h.store.Close(); err != nil {
		return err
	}
	if err := h.open(); err != nil {
		return err
	}
	if _, err := h.store.RecoverRunning(ctx); err != nil {
		return err
	}
	h.rep.Restarts++
	jobs, err := h.store.List(ctx, 1<<30)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if j.Status == domain.JobRunning || j.Status == domain.JobPublishing {
			h.rep.StuckAfterRestart++
		}
	}
	return nil
}

func (h *harness) album(ctx context.Context, i int) error {
	dir := filepath.Join(h.watch, fmt.Sprintf("album-%06d", i))
	folder := corpus.Folder{
		CueName: "album.cue", Encoding: "utf-8", Newline: "lf",
		Cue: fmt.Sprintf("PERFORMER \"Soak Artist\"\nTITLE \"Soak Album %06d\"\nREM DATE 2026\nFILE \"album.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:03:00\n", i),
		// Silence is identical in every album; a per-album byte keeps the
		// content fingerprint unique so dedup does not skip it.
		Audio: []corpus.Audio{{Name: "album.wav", Format: "wav", Seconds: 6, Rate: 44100, Bits: 16, Channels: 2}},
	}
	if err := corpus.WriteFolder(dir, folder); err != nil {
		return fmt.Errorf("soak: fixture %d: %w", i, err)
	}
	image := filepath.Join(dir, "album.wav")
	if err := stampLastSample(image, i); err != nil {
		return err
	}
	before, err := fileHash(image)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	jctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	fail := func(stage string, err error) {
		h.rep.Failures++
		h.rep.Errors = append(h.rep.Errors, fmt.Sprintf("album %d %s: %v", i, stage, err))
	}
	if _, _, err := app.ScanDir(jctx, dir, h.store, "shntool", os.ReadFile, listDir); err != nil {
		fail("scan", err)
		return nil
	}
	if i%h.cfg.RestartEvery == 0 {
		// Crash with the job claimed: startup must requeue it.
		if _, err := h.store.ClaimNextQueued(jctx, time.Now().UTC()); err != nil {
			fail("claim before restart", err)
			return nil
		}
		if err := h.restart(jctx); err != nil {
			return fmt.Errorf("soak: restart: %w", err)
		}
	}
	job, err := h.store.ClaimNextQueued(jctx, time.Now().UTC())
	if err != nil {
		fail("claim", err)
		return nil
	}
	finished, err := h.runner().RunJob(jctx, job, h.out, false)
	switch {
	case err != nil:
		fail("run", err)
	case finished.Status != domain.JobCompleted:
		fail("run", fmt.Errorf("status %s", finished.Status))
	default:
		if problem := checkPublished(finished.OutDir, 2); problem != "" {
			h.rep.FalseCompleted++
			h.rep.Errors = append(h.rep.Errors, fmt.Sprintf("album %d false completed: %s", i, problem))
		} else {
			h.rep.Completed++
		}
		_ = os.RemoveAll(finished.OutDir)
	}
	after, err := fileHash(image)
	if err != nil || after != before {
		h.rep.DamagedOriginals++
	}
	return nil
}

func (h *harness) runner() app.JobRunner {
	cmd := execRunner{}
	audio := metaflac.New(cmd, "metaflac")
	return app.JobRunner{
		Store:          h.store,
		Splitter:       shntool.New(cmd, "shntool"),
		SampleSplitter: flacsplit.New(cmd, "flac"),
		PCM:            pcm.New("flac"),
		Encoder:        audio,
		Transcoder:     ffmpeg.New(cmd, "ffmpeg"),
		Inspector:      audio,
		WAVInspector:   wavduration.New(nil),
		Tagger:         audio,
		Preflight:      &app.Preflight{Probe: fsadapter.NewFileSafetyProbe(), StabilityGap: time.Millisecond},
		ReadFile:       os.ReadFile,
		Settings:       func() domain.Settings { return domain.Settings{} },
	}
}

func (h *harness) backupRestore(ctx context.Context, i int) error {
	dir := filepath.Join(h.cfg.Dir, "backups")
	backup := filepath.Join(dir, fmt.Sprintf("cuearr-%06d.db", i))
	restored := filepath.Join(dir, "restored.db")
	defer os.Remove(backup)
	defer os.Remove(restored)
	_ = os.Remove(restored)
	if err := h.store.Backup(ctx, backup); err != nil {
		return err
	}
	if err := sqlite.RestoreFile(ctx, backup, restored); err != nil {
		return err
	}
	rs, err := sqlite.Open(restored)
	if err != nil {
		return err
	}
	defer rs.Close()
	got, err := rs.List(ctx, 1<<30)
	if err != nil {
		return err
	}
	want, err := h.store.List(ctx, 1<<30)
	if err != nil {
		return err
	}
	if len(got) != len(want) {
		return fmt.Errorf("restored %d jobs, live has %d", len(got), len(want))
	}
	h.rep.Backups++
	return nil
}

func (h *harness) sample(i int) {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s := Sample{Iteration: i, Elapsed: time.Since(h.start), Goroutines: runtime.NumGoroutine(), HeapAlloc: ms.HeapAlloc, OpenFDs: openFDs(), DBBytes: fileSize(h.db) + fileSize(h.db+"-wal")}
	if jobs, err := h.store.List(context.Background(), 1<<30); err == nil {
		s.Jobs = len(jobs)
	}
	h.rep.Samples = append(h.rep.Samples, s)
	if h.cfg.Logf != nil {
		h.cfg.Logf("soak album=%d elapsed=%s goroutines=%d heap=%dKiB fds=%d db=%dKiB jobs=%d failures=%d",
			s.Iteration, s.Elapsed.Round(time.Second), s.Goroutines, s.HeapAlloc>>10, s.OpenFDs, s.DBBytes>>10, s.Jobs, h.rep.Failures)
	}
}

func checkPublished(dir string, tracks int) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err.Error()
	}
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".flac") {
			info, err := e.Info()
			if err != nil || info.Size() == 0 {
				return "empty track " + e.Name()
			}
			n++
		}
	}
	if n != tracks {
		return fmt.Sprintf("%d tracks published, want %d", n, tracks)
	}
	return ""
}

// stampLastSample writes the album number into the final PCM sample so every
// synthetic image has its own fingerprint without audible content.
func stampLastSample(path string, i int) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	_, err = f.WriteAt([]byte{byte(i), byte(i >> 8), byte(i >> 16), byte(i >> 24)}, info.Size()-4)
	return err
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func openFDs() int {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func listDir(path string) ([]domain.DirEntry, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	out := make([]domain.DirEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, domain.DirEntry{Name: e.Name()})
	}
	return out, nil
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (string, string, int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return out.String(), errb.String(), exitErr.ExitCode(), nil
	}
	if err != nil {
		return out.String(), errb.String(), -1, err
	}
	return out.String(), errb.String(), 0, nil
}
