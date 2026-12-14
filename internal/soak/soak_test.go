package soak_test

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/soak"
)

// TestSoak runs the fast mode by default (a few albums, two crash/restart
// cycles, two hot backup + restore cycles). CUEARR_SOAK_DURATION=168h turns it
// into the v1.0 soak gate; scripts/soak.sh sets that up (docs/soak.md).
//
// CUEARR_SOAK_DIR keeps the work directory, CUEARR_SOAK_REPORT=<file.md>
// writes the report.
func TestSoak(t *testing.T) {
	for _, tool := range soak.Tools {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("CUEARR_REQUIRE_SHNTOOL") == "1" {
				t.Fatalf("soak needs %s in PATH: %v", tool, err)
			}
			t.Skipf("soak needs %s in PATH", tool)
		}
	}
	cfg := soak.Config{Dir: t.TempDir(), MaxIterations: 6, RestartEvery: 2, BackupEvery: 3, SampleEvery: 1, Logf: t.Logf}
	if dir := os.Getenv("CUEARR_SOAK_DIR"); dir != "" {
		cfg.Dir = dir
	}
	if v := os.Getenv("CUEARR_SOAK_DURATION"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatalf("CUEARR_SOAK_DURATION: %v", err)
		}
		cfg.Duration, cfg.MaxIterations = d, 0
		cfg.RestartEvery, cfg.BackupEvery, cfg.SampleEvery = 10, 50, 25
	}
	rep, err := soak.Run(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("CUEARR_SOAK_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(rep.Markdown()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("soak: %d albums, %d completed, %d restarts, %d backups", rep.Iterations, rep.Completed, rep.Restarts, rep.Backups)
	if err := rep.GateError(); err != nil {
		t.Fatalf("soak gate: %v", err)
	}
	if cfg.MaxIterations > 0 && (rep.Completed != cfg.MaxIterations || rep.Restarts < 2 || rep.Backups < 2) {
		t.Fatalf("fast mode incomplete: %+v", rep)
	}
}

func TestGateCatchesDriftAndFalseCompleted(t *testing.T) {
	rep := soak.Report{Iterations: 3, FalseCompleted: 1, Samples: []soak.Sample{
		{Goroutines: 10, OpenFDs: 8, HeapAlloc: 1 << 20},
		{Goroutines: 40, OpenFDs: 30, HeapAlloc: 200 << 20},
	}}
	err := rep.GateError()
	if err == nil {
		t.Fatal("gate passed a leaking run")
	}
	for _, want := range []string{"false completed", "goroutines grew", "open fds grew", "heap grew"} {
		if !contains(err.Error(), want) {
			t.Errorf("gate error %q lacks %q", err, want)
		}
	}
	ok := soak.Report{Iterations: 1, Samples: []soak.Sample{{Goroutines: 5, OpenFDs: 7}, {Goroutines: 6, OpenFDs: 7}}}
	if err := ok.GateError(); err != nil {
		t.Fatalf("steady run failed the gate: %v", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
