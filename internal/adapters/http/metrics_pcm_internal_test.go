package httpapi

import (
	"strings"
	"testing"
)

func TestRenderPCMMismatchMetrics(t *testing.T) {
	out := renderPCMMismatchMetrics(3)
	if !strings.Contains(out, "# TYPE cuearr_verify_pcm_mismatches_total counter\n") ||
		!strings.Contains(out, "cuearr_verify_pcm_mismatches_total 3\n") {
		t.Fatalf("metrics=%q", out)
	}
}
