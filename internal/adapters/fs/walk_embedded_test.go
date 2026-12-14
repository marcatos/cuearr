package fs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWalkCueDirsIncludesSingleFLACAndWavPackFolders(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string, files ...string) string {
		dir := filepath.Join(root, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	withCue := mk("cue", "a.cue", "a.flac")
	single := mk("single", "album.flac", "cover.jpg")
	singleWV := mk("singlewv", "album.WV", "rip.log")
	mk("pertrack", "01.flac", "02.flac")
	mk("wavonly", "album.wav")
	mk("mixed", "album.flac", "album.ape")
	mk("twowv", "a.wv", "b.wv")
	mk("singleape", "album.ape")
	got, err := WalkCueDirs(context.Background(), []string{root}, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{withCue: true, single: true, singleWV: true}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, dir := range got {
		if !want[dir] {
			t.Fatalf("unexpected %s in %v", dir, got)
		}
	}
}
