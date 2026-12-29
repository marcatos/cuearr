package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestArtworkDirectoriesOptInAndPublish(t *testing.T) {
	src, staging := t.TempDir(), t.TempDir()
	files := map[string]string{
		"cover.jpg":                sidecarContent("cover.jpg"),
		"Artwork/Front.jpg":        sidecarContent("Front.jpg"),
		"Artwork/Booklet/page.png": sidecarContent("page.png"),
		"Scans/booklet.pdf":        "%PDF-1.4 synthetic",
		"Covers/back.tiff":         "II\x2a\x00synthetic",
		"Artwork/bogus.png":        "not an image",
		"Artwork/run.sh":           "not an artwork file",
		"Artwork/album.flac":       "not an artwork file",
		"Artwork/.hidden.jpg":      sidecarContent(".hidden.jpg"),
		"Other/cover.jpg":          sidecarContent("cover.jpg"),
	}
	for name, value := range files {
		path := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(src, "Other"), filepath.Join(src, "Artwork", "linked")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(src, "cover.jpg"), filepath.Join(src, "Artwork", "linked.jpg")); err != nil {
		t.Fatal(err)
	}
	defaultPreview, err := PreviewSidecars(src, nil)
	if err != nil || !reflect.DeepEqual(defaultPreview.Copied, []string{"cover.jpg"}) {
		t.Fatalf("default=%+v err=%v", defaultPreview, err)
	}
	preview, err := PreviewSidecarsWithArtwork(src, nil, true)
	want := []string{"cover.jpg", "Artwork/Booklet/page.png", "Artwork/Front.jpg", "Covers/back.tiff", "Scans/booklet.pdf"}
	for i := range want {
		want[i] = filepath.FromSlash(want[i])
	}
	if err != nil || !reflect.DeepEqual(preview.Copied, want) {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	res, err := StageSidecarsWithArtwork(src, staging, nil, true)
	if err != nil || !reflect.DeepEqual(res.Copied, want) || !reflect.DeepEqual(res.Skipped, preview.Skipped) {
		t.Fatalf("stage=%+v err=%v", res, err)
	}
	writeSidecarFile(t, filepath.Join(staging, "01.flac"), 0, 0o644)
	final := filepath.Join(t.TempDir(), "Album")
	if _, err := PublishTracksWith(staging, final, "artwork-test", []string{"01.flac"}, PublishReplaceDir, PublicationExtras{Sidecars: res}); err != nil {
		t.Fatal(err)
	}
	for _, name := range want {
		data, err := os.ReadFile(filepath.Join(final, name))
		if err != nil || string(data) != files[filepath.ToSlash(name)] {
			t.Fatalf("published %s: %q %v", name, data, err)
		}
	}
	if got := readManifest(t, final).Sidecars; !reflect.DeepEqual(got, want) {
		t.Fatalf("manifest=%v", got)
	}
	for name := range files {
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(name)))
		if err != nil || string(data) != files[name] {
			t.Fatalf("source %s changed", name)
		}
	}
}

func TestArtworkDirectoriesRetainedAcrossDiscJoin(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	publishDisc(t, base, final, "job-cd1", []int{1}, 0, map[string]string{"1-01 - A.flac": "a"}, PublicationExtras{})
	name := filepath.Join("Artwork", "scan.png")
	if err := os.MkdirAll(filepath.Join(final, "Artwork"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSidecarFile(t, filepath.Join(final, name), 0, 0o644)
	m := readManifest(t, final)
	m.Sidecars = []string{name}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(final, publicationFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - B.flac": "b"}, PublicationExtras{})
	assertContent(t, filepath.Join(final, name), sidecarContent("scan.png"))
	if got := readManifest(t, final).Sidecars; !reflect.DeepEqual(got, []string{name}) {
		t.Fatalf("sidecars=%v", got)
	}
}
