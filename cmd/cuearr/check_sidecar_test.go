package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheckPreviewsSidecarsWithoutWriting(t *testing.T) {
	dir := writeAlbum(t, []byte(checkCue), "album.wav", silenceWAVBytes(6))
	files := map[string]string{
		"cover.jpg":    "\xff\xd8\xff\xe0cover",
		"rip.log":      "EAC extraction logfile",
		"folder.png":   "plain text, not a PNG",
		"playlist.m3u": "01 - One.flac",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Dir(filepath.Dir(dir))
	before := treeState(t, root)
	code, r := checkJSON(t, dir)
	if code != checkExitOK {
		t.Fatalf("exit=%d report=%+v", code, r)
	}
	if want := []string{"cover.jpg", "rip.log"}; !reflect.DeepEqual(r.Sidecars, want) {
		t.Fatalf("sidecars=%v want %v", r.Sidecars, want)
	}
	if want := []CheckSidecarSkip{{Name: "folder.png", Reason: "not a JPEG or PNG image"}}; !reflect.DeepEqual(r.SidecarsSkipped, want) {
		t.Fatalf("skipped=%v want %v", r.SidecarsSkipped, want)
	}
	_, text, _ := runCheckT(t, dir)
	for _, want := range []string{"Sidecars: cover.jpg, rip.log (published only with copy_sidecar_assets on)", "Sidecar:  folder.png skipped (not a JPEG or PNG image)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("text report missing %q:\n%s", want, text)
		}
	}
	if after := treeState(t, root); after != before {
		t.Fatalf("check changed the filesystem:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestCheckWithoutSidecarsOmitsThem(t *testing.T) {
	dir := writeAlbum(t, []byte(checkCue), "album.wav", silenceWAVBytes(6))
	code, r := checkJSON(t, dir)
	if code != checkExitOK || r.Sidecars != nil || r.SidecarsSkipped != nil {
		t.Fatalf("exit=%d sidecars=%v skipped=%v", code, r.Sidecars, r.SidecarsSkipped)
	}
}
