package flacsplit

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/domain"
)

type recordedRun struct {
	args [][]string
}

func (r *recordedRun) Run(_ context.Context, name string, args ...string) (string, string, int, error) {
	r.args = append(r.args, append([]string{name}, args...))
	return "", "", 0, nil
}

func TestSplitSamples_PassesSkipAndUntil(t *testing.T) {
	run := &recordedRun{}
	out := t.TempDir()
	result, err := New(run, "flac").SplitSamples(context.Background(), "/audio/album.flac", []domain.SampleSpan{
		{Start: 0, End: 88200},
		{Start: 88200, End: 176400},
	}, out)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.OutputFiles) != 2 || len(run.args) != 2 {
		t.Fatalf("files=%d calls=%d", len(result.OutputFiles), len(run.args))
	}
	first := strings.Join(run.args[0], " ")
	second := strings.Join(run.args[1], " ")
	if !strings.Contains(first, "--skip=0") || !strings.Contains(first, "--until=88200") || !strings.Contains(first, filepath.Join(out, "01.flac")) {
		t.Fatalf("first=%s", first)
	}
	if !strings.Contains(second, "--skip=88200") || !strings.Contains(second, "--until=176400") || !strings.Contains(second, filepath.Join(out, "02.flac")) {
		t.Fatalf("second=%s", second)
	}
}

func TestSplitSamples_StopsOnInvertedRange(t *testing.T) {
	run := &recordedRun{}
	_, err := New(run, "flac").SplitSamples(context.Background(), "/audio/album.flac", []domain.SampleSpan{
		{Start: 10, End: 4},
	}, t.TempDir())
	if err == nil || len(run.args) != 0 {
		t.Fatalf("err=%v calls=%d", err, len(run.args))
	}
}
