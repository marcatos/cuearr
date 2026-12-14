package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A CD2/ sibling folder previews joining the disc 1 already published in the
// same album folder; a disc of a different box set is rejected. Neither
// writes anything.
func TestCheckPreviewsDiscJoin(t *testing.T) {
	cue := strings.Replace(checkCue, "TITLE \"Check Album\"", "TITLE \"Check Album (CD2)\"\nREM DISCNUMBER 2", 1)
	dir := writeAlbum(t, []byte(cue), "album.wav", silenceWAVBytes(6))
	root := filepath.Dir(filepath.Dir(dir))
	out := filepath.Join(root, "out")
	final := filepath.Join(out, "Check Artist - Check Album (2001)")
	if err := os.MkdirAll(final, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(final, "1-01 - One.flac"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(final, ".cuearr-publication.json")
	if err := os.WriteFile(manifest, []byte(`{"job_id":"job-cd1","files":["1-01 - One.flac"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	before := treeState(t, root)
	code, r := checkJSON(t, dir, "--out", out)
	if code != checkExitOK || r.Verdict != "would_split" {
		t.Fatalf("exit=%d report=%+v", code, r)
	}
	if r.Album != "Check Album" || r.AlbumDir != "Check Artist - Check Album (2001)" {
		t.Fatalf("album=%q dir=%q", r.Album, r.AlbumDir)
	}
	if len(r.JoinsDiscs) != 1 || r.JoinsDiscs[0] != 1 || len(r.Discs) != 1 || r.Discs[0] != 2 {
		t.Fatalf("joins=%v discs=%v", r.JoinsDiscs, r.Discs)
	}
	for _, w := range r.Warnings {
		if strings.Contains(w, "replaces the tracks") {
			t.Fatalf("unexpected replace warning: %v", r.Warnings)
		}
	}
	_, text, _ := runCheckT(t, dir, "--out", out)
	if !strings.Contains(text, "Joins:    disc [1] already published there stays; this sheet replaces only disc [2]") {
		t.Fatalf("text:\n%s", text)
	}
	if after := treeState(t, root); after != before {
		t.Fatal("check changed the filesystem")
	}

	// The published disc belongs to a 3-disc set; this sheet says 2 discs.
	if err := os.WriteFile(manifest, []byte(`{"job_id":"job-cd1","files":["1-01 - One.flac"],"disc_total":3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cue2 := strings.Replace(cue, "REM DISCNUMBER 2", "REM DISCNUMBER 2\nREM TOTALDISCS 2", 1)
	if err := os.WriteFile(filepath.Join(dir, "album.cue"), []byte(cue2), 0o644); err != nil {
		t.Fatal(err)
	}
	before = treeState(t, root)
	code, r = checkJSON(t, dir, "--out", out)
	if code == checkExitOK || r.Verdict != "rejected" || !strings.Contains(r.Error, "already holds another disc") {
		t.Fatalf("exit=%d report=%+v", code, r)
	}
	if after := treeState(t, root); after != before {
		t.Fatal("check changed the filesystem")
	}
}
