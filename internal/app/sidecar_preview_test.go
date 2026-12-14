package app

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestPreviewSidecarsMatchesStageAndWritesNothing keeps "cuearr check" honest:
// the preview must pick and skip exactly what the publish step does.
func TestPreviewSidecarsMatchesStageAndWritesNothing(t *testing.T) {
	src := t.TempDir()
	writeSidecarFile(t, filepath.Join(src, "cover.jpg"), 0, 0o644)
	writeSidecarFile(t, filepath.Join(src, "rip.log"), 0, 0o644)
	writeSidecarFile(t, filepath.Join(src, "disc.accurip"), 0, 0o644)
	writeSidecarFile(t, filepath.Join(src, "playlist.m3u"), 0, 0o644) // not allow-listed
	writeSidecarFile(t, filepath.Join(src, "huge.log"), MaxSidecarLogBytes+1, 0o644)
	writeSidecarFile(t, filepath.Join(src, "01 - One.log"), 0, 0o644) // collides with reserved
	if err := os.WriteFile(filepath.Join(src, "folder.png"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	reserved := []string{"01 - One.log"}
	before, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewSidecars(src, reserved)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Dir != "" {
		t.Fatalf("preview has a staging dir: %q", preview.Dir)
	}
	after, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("preview changed the source folder: %d -> %d entries", len(before), len(after))
	}
	staged, err := StageSidecars(src, t.TempDir(), reserved)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(preview.Copied, staged.Copied) || !reflect.DeepEqual(preview.Skipped, staged.Skipped) {
		t.Fatalf("preview %+v != stage %+v", preview, staged)
	}
	if want := []string{"cover.jpg", "disc.accurip", "rip.log"}; !reflect.DeepEqual(preview.Copied, want) {
		t.Fatalf("copied=%v want %v", preview.Copied, want)
	}
	reasons := map[string]string{}
	for _, s := range preview.Skipped {
		reasons[s.Name] = s.Reason
	}
	for name, want := range map[string]string{"huge.log": "larger than 5 MiB", "01 - One.log": "name collides with a published file", "folder.png": "not a JPEG or PNG image"} {
		if reasons[name] != want {
			t.Errorf("%s: reason %q, want %q (all: %v)", name, reasons[name], want, reasons)
		}
	}
	if _, listed := reasons["playlist.m3u"]; listed {
		t.Error("non-allowlisted .m3u reported as a sidecar candidate")
	}
}
