//go:build corpus

package corpus_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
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

// TestCorpus runs every declared case through ScanDir (detection + enqueue on
// a real SQLite store) and JobRunner.RunJob with the production adapters
// (shntool, flac sample splitter, ffmpeg, metaflac, file-safety preflight).
//
// CUEARR_CORPUS_REPORT=<file.md> writes the Markdown report, and
// CUEARR_CORPUS_JSON=<file.json> the JSON summary.
func TestCorpus(t *testing.T) {
	for _, tool := range []string{"shntool", "flac", "metaflac", "ffmpeg", "wavpack", "wvtag"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("corpus needs %s in PATH: %v", tool, err)
		}
	}
	manifest, err := corpus.Load(filepath.Join("..", "..", "testdata", "corpus", "manifest.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	var results []corpus.Result
	for _, c := range manifest.Cases {
		r := runCase(t, c)
		results = append(results, r)
		status := "pass"
		if !r.Pass {
			status = "FAIL"
		}
		t.Logf("%-4s %-34s expect=%-9s outcome=%-9s stage=%-6s %s", status, c.ID, c.Expect, r.Outcome, r.Stage, r.Detail)
	}
	report := corpus.Markdown(results)
	if path := os.Getenv("CUEARR_CORPUS_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if path := os.Getenv("CUEARR_CORPUS_JSON"); path != "" {
		data, err := corpus.JSON(results)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := corpus.Summarize(results)
	t.Logf("corpus: %d/%d passed, completed pass rate %.1f%%, false completed %d", s.Passed, s.Total, 100*s.CompletedPassRate, s.FalseCompleted)
	for _, r := range results {
		if !r.Pass {
			t.Errorf("case %s: expect %s, got %s (%s)", r.ID, r.Expect, r.Outcome, r.Detail)
		}
	}
	if err := s.GateError(); err != nil {
		t.Fatalf("corpus gate: %v", err)
	}
}

type pipeline struct {
	store    *sqlite.Store
	out      string
	pre      string
	sidecars bool
}

func runCase(t *testing.T, c corpus.Case) corpus.Result {
	t.Helper()
	res := corpus.Result{ID: c.ID, Category: c.Category, Expect: c.Expect}
	root := t.TempDir()
	store, err := sqlite.Open(filepath.Join(root, "cuearr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	p := pipeline{store: store, out: filepath.Join(root, "out"), pre: c.Pregap, sidecars: c.CopySidecars}
	if err := os.MkdirAll(p.out, 0o755); err != nil {
		t.Fatal(err)
	}
	for i, prior := range c.Prior {
		dir := filepath.Join(root, "watch", fallback(prior.Dir, fmt.Sprintf("prior%d", i)))
		if err := corpus.WriteFolder(dir, prior); err != nil {
			t.Fatalf("%s: prior fixture: %v", c.ID, err)
		}
		if job, stage, err := p.run(dir); err != nil || job.Status != domain.JobCompleted {
			t.Fatalf("%s: prior folder %s did not complete at %s: %v", c.ID, prior.Dir, stage, err)
		}
	}
	dir := filepath.Join(root, "watch", fallback(c.Dir, "album"))
	if err := corpus.WriteFolder(dir, c.Folder); err != nil {
		t.Fatalf("%s: fixture: %v", c.ID, err)
	}
	job, stage, runErr := p.run(dir)
	if runErr != nil {
		res.Outcome, res.Stage, res.Detail = corpus.ExpectRejected, stage, runErr.Error()
		res.Pass = c.Expect == corpus.ExpectRejected && (c.Error == "" || strings.Contains(runErr.Error(), c.Error))
		if c.Expect == corpus.ExpectRejected && !res.Pass {
			res.Detail = fmt.Sprintf("error %q does not contain %q", runErr.Error(), c.Error)
		}
		return res
	}
	res.Outcome = corpus.ExpectCompleted
	if c.Expect != corpus.ExpectCompleted {
		res.Detail = "completed: " + job.OutDir
		return res
	}
	if problem := checkOutput(c, job, dir); problem != "" {
		res.Detail = problem
		return res
	}
	res.Pass = true
	return res
}

func (p pipeline) run(dir string) (domain.Job, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, _, err := app.ScanDir(ctx, dir, p.store, "shntool", os.ReadFile, listDir); err != nil {
		return domain.Job{}, "detect", err
	}
	job, err := p.store.ClaimNextQueued(ctx, time.Now().UTC())
	if err != nil {
		return domain.Job{}, "detect", fmt.Errorf("no queued job: %w", err)
	}
	cmd := execRunner{}
	audio := metaflac.New(cmd, "metaflac")
	runner := app.JobRunner{
		Store:          p.store,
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
		Settings:       func() domain.Settings { return domain.Settings{Pregap: p.pre, CopySidecarAssets: p.sidecars} },
	}
	finished, err := runner.RunJob(ctx, job, p.out, false)
	if err != nil {
		return finished, "run", err
	}
	if finished.Status != domain.JobCompleted {
		return finished, "run", fmt.Errorf("job status %s", finished.Status)
	}
	return finished, "", nil
}

func checkOutput(c corpus.Case, job domain.Job, sourceDir string) string {
	entries, err := os.ReadDir(job.OutDir)
	if err != nil {
		return err.Error()
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".flac") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) != c.Tracks {
		return fmt.Sprintf("tracks=%d want %d: %v", len(names), c.Tracks, names)
	}
	if c.AlbumDir != "" && filepath.Base(job.OutDir) != c.AlbumDir {
		return fmt.Sprintf("album dir=%q want %q", filepath.Base(job.OutDir), c.AlbumDir)
	}
	if len(c.Files) > 0 {
		want := append([]string(nil), c.Files...)
		sort.Strings(want)
		if strings.Join(names, "|") != strings.Join(want, "|") {
			return fmt.Sprintf("files=%q want %q", names, want)
		}
	}
	for _, name := range names {
		if out, err := exec.Command("flac", "-t", "-s", filepath.Join(job.OutDir, name)).CombinedOutput(); err != nil {
			return fmt.Sprintf("%s does not decode: %v %s", name, err, out)
		}
	}
	for file, tags := range c.Tags {
		for field, want := range tags {
			out, err := exec.Command("metaflac", "--show-tag="+field, filepath.Join(job.OutDir, file)).Output()
			if err != nil {
				return fmt.Sprintf("%s %s: %v", file, field, err)
			}
			got := strings.TrimSpace(string(out))
			if want == "" {
				if got != "" {
					return fmt.Sprintf("%s tag %q must be absent", file, got)
				}
				continue
			}
			if got != field+"="+want {
				return fmt.Sprintf("%s tag %q want %s=%s", file, got, field, want)
			}
		}
	}
	for _, name := range c.Sidecars {
		got, err := os.ReadFile(filepath.Join(job.OutDir, name))
		if err != nil {
			return fmt.Sprintf("sidecar %s not published: %v", name, err)
		}
		src, err := os.ReadFile(filepath.Join(sourceDir, name))
		if err != nil || !bytes.Equal(got, src) {
			return fmt.Sprintf("sidecar %s differs from the source (err=%v)", name, err)
		}
	}
	for _, name := range c.Absent {
		if _, err := os.Lstat(filepath.Join(job.OutDir, name)); err == nil {
			return fmt.Sprintf("%s must not be published", name)
		}
	}
	return ""
}

func fallback(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
