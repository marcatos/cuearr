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
	// PCMVerified holds one bit-exact proof per source image, in order.
	PCMVerified []PCMDigest
}

// PCMDigest is the SHA-256 of decoded PCM that the split tracks were proven
// to match, and the base name of the source image it covers.
type PCMDigest struct {
	Source string
	SHA256 string
}

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, exitCode int, err error)
}
