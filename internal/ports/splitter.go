package ports

import (
	"context"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
)

type Splitter interface {
	Name() string
	Available(ctx context.Context) error
	Split(ctx context.Context, plan domain.SplitPlan, outDir string) (result SplitResult, err error)
}

// SampleSplitter cuts an image at exact PCM sample offsets.
// shntool is not used: it seeks as 16-bit 44.1 kHz stereo.
type SampleSplitter interface {
	SplitSamples(ctx context.Context, sourcePath string, spans []domain.SampleSpan, outDir string) (SplitResult, error)
}

type SplitResult struct {
	OutputFiles []string
	Log         string
	Duration    time.Duration
}

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, exitCode int, err error)
}
