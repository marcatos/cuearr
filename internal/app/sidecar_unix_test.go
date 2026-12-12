//go:build unix

package app

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestStageSidecarsSkipsFIFO(t *testing.T) {
	src, staging := t.TempDir(), t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(src, "rip.log"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	writeSidecarFile(t, filepath.Join(src, "cover.png"), 0, 0o644)
	res, err := StageSidecars(src, staging, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Copied) != 1 || res.Copied[0] != "cover.png" {
		t.Fatalf("copied=%v", res.Copied)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Name != "rip.log" || res.Skipped[0].Reason != "not a regular file" {
		t.Fatalf("skipped=%+v", res.Skipped)
	}
}
