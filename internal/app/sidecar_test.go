package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeSidecarFile(t *testing.T, path string, size int64, mode os.FileMode) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(sidecarContent(filepath.Base(path))); err != nil {
		t.Fatal(err)
	}
	if size > 0 {
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// sidecarContent is the test content for name: artwork gets a real signature.
func sidecarContent(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg":
		return "\xff\xd8\xff\xe0" + name
	case ".png":
		return "\x89PNG\r\n\x1a\n" + name
	}
	return name
}

func TestStageSidecarsRejectsArtworkWithoutImageSignature(t *testing.T) {
	src, staging := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "cover.jpg"), []byte("#!/bin/sh\necho pwned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "folder.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// A PNG named .jpg is still an image and is kept.
	if err := os.WriteFile(filepath.Join(src, "front.jpg"), []byte(sidecarContent("x.png")), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := StageSidecars(src, staging, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Copied, []string{"front.jpg"}) {
		t.Fatalf("copied=%v", res.Copied)
	}
	want := []SidecarSkip{{"cover.jpg", "not a JPEG or PNG image"}, {"folder.png", "not a JPEG or PNG image"}}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Fatalf("skipped=%+v", res.Skipped)
	}
	if _, err := os.Stat(filepath.Join(res.Dir, "cover.jpg")); !os.IsNotExist(err) {
		t.Fatalf("rejected artwork left a partial copy: %v", err)
	}
}

func TestSidecarLimitAllowlist(t *testing.T) {
	for name, want := range map[string]int64{
		"cover.jpg": MaxSidecarArtworkBytes, "COVER.JPEG": MaxSidecarArtworkBytes, "Folder.PNG": MaxSidecarArtworkBytes,
		"front.jpeg": MaxSidecarArtworkBytes, "album.png": MaxSidecarArtworkBytes, "Album.JPG": MaxSidecarArtworkBytes,
		"eac.log": MaxSidecarLogBytes, "Rip.LOG": MaxSidecarLogBytes, "disc.accurip": MaxSidecarLogBytes,
		"album.cue": 0, "album.flac": 0, "01.flac": 0, "album.wav": 0, "run.sh": 0, "setup.exe": 0,
		"album.jpeg": 0, "back.jpg": 0, "cover.gif": 0, "cover.jpg.exe": 0, "log": 0, "notes.txt": 0,
	} {
		if got := sidecarLimit(name); got != want {
			t.Errorf("sidecarLimit(%q)=%d want %d", name, got, want)
		}
	}
}

func TestStageSidecarsCopiesOnlySafeAllowlistedFiles(t *testing.T) {
	src := t.TempDir()
	outside := t.TempDir()
	staging := t.TempDir()
	for _, name := range []string{"cover.jpg", "Folder.PNG", "eac.log", "disc.accurip"} {
		writeSidecarFile(t, filepath.Join(src, name), 0, 0o644)
	}
	// An executable bit on the source must not survive the copy.
	writeSidecarFile(t, filepath.Join(src, "front.jpeg"), 0, 0o755)
	for _, name := range []string{"album.cue", "run.sh", "album.flac", "album.wav", ".cover.jpg", ".hidden.log", "notes.txt"} {
		writeSidecarFile(t, filepath.Join(src, name), 0, 0o644)
	}
	writeSidecarFile(t, filepath.Join(src, "album.png"), MaxSidecarArtworkBytes+1, 0o644)
	writeSidecarFile(t, filepath.Join(src, "big.log"), MaxSidecarLogBytes+1, 0o644)
	if err := os.Mkdir(filepath.Join(src, "scans"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSidecarFile(t, filepath.Join(src, "scans", "cover.png"), 0, 0o644)
	if err := os.Mkdir(filepath.Join(src, "folder.jpg"), 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "secret.txt")
	writeSidecarFile(t, secret, 0, 0o600)
	if err := os.Symlink(secret, filepath.Join(src, "front.png")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(secret, filepath.Join(src, "linked.log")); err != nil {
		t.Fatal(err)
	}
	writeSidecarFile(t, filepath.Join(src, "01 - One.log"), 0, 0o644)

	res, err := StageSidecars(src, staging, []string{"01 - One.log"})
	if err != nil {
		t.Fatal(err)
	}
	wantCopied := []string{"Folder.PNG", "cover.jpg", "disc.accurip", "eac.log", "front.jpeg"}
	if !reflect.DeepEqual(res.Copied, wantCopied) {
		t.Fatalf("copied=%v want %v", res.Copied, wantCopied)
	}
	skipped := map[string]string{}
	for _, s := range res.Skipped {
		skipped[s.Name] = s.Reason
	}
	for name, reason := range map[string]string{
		"album.png": "larger than 25 MiB", "big.log": "larger than 5 MiB",
		"front.png": "not a regular file", "linked.log": "not a regular file", "folder.jpg": "not a regular file",
		"01 - One.log": "name collides with a published file",
	} {
		if skipped[name] != reason {
			t.Errorf("skip %s: got %q want %q", name, skipped[name], reason)
		}
	}
	for _, name := range []string{".cover.jpg", ".hidden.log", "album.cue", "run.sh", "album.flac", "scans"} {
		if _, ok := skipped[name]; ok {
			t.Errorf("%s should be ignored silently, got skip entry", name)
		}
	}
	entries, err := os.ReadDir(res.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(wantCopied) {
		t.Fatalf("staged %d files, want %d", len(entries), len(wantCopied))
	}
	for _, e := range entries {
		info, err := os.Lstat(filepath.Join(res.Dir, e.Name()))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o644 {
			t.Fatalf("%s staged as %v (%v)", e.Name(), info.Mode(), err)
		}
		data, _ := os.ReadFile(filepath.Join(res.Dir, e.Name()))
		if string(data) != sidecarContent(e.Name()) {
			t.Fatalf("%s content %q", e.Name(), data)
		}
	}
	log := sidecarLog(res)
	for _, want := range []string{"sidecar files copied:", "- cover.jpg", "sidecar skipped: album.png (larger than 25 MiB)", "sidecar skipped: front.png (not a regular file)"} {
		if !strings.Contains(log, want) {
			t.Errorf("log missing %q:\n%s", want, log)
		}
	}
}

func TestStageSidecarsEmptyFolderCreatesNothing(t *testing.T) {
	src, staging := t.TempDir(), t.TempDir()
	writeSidecarFile(t, filepath.Join(src, "album.cue"), 0, 0o644)
	res, err := StageSidecars(src, staging, nil)
	if err != nil || len(res.Copied) != 0 || len(res.Skipped) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := os.Stat(res.Dir); !os.IsNotExist(err) {
		t.Fatalf("sidecar dir created for nothing: %v", err)
	}
	if sidecarLog(res) != "" {
		t.Fatal("empty result must not add log lines")
	}
}

func TestStageSidecarsCapsFileCount(t *testing.T) {
	src, staging := t.TempDir(), t.TempDir()
	for i := 0; i < maxSidecarFiles+3; i++ {
		writeSidecarFile(t, filepath.Join(src, "rip"+strings.Repeat("x", i)+".log"), 0, 0o644)
	}
	res, err := StageSidecars(src, staging, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Copied) != maxSidecarFiles || len(res.Skipped) != 3 {
		t.Fatalf("copied=%d skipped=%d", len(res.Copied), len(res.Skipped))
	}
}

func TestPublishTracksWithSidecarsIsAtomicAndNeverOverwritesTracks(t *testing.T) {
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	sidecars := filepath.Join(staging, sidecarStagingDir)
	if err := os.MkdirAll(sidecars, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSidecarFile(t, filepath.Join(staging, "01.flac"), 0, 0o644)
	writeSidecarFile(t, filepath.Join(sidecars, "cover.jpg"), 0, 0o644)
	writeSidecarFile(t, filepath.Join(sidecars, "eac.log"), 0, 0o644)
	// A hostile result naming a track must not replace the track.
	if err := os.WriteFile(filepath.Join(sidecars, "01.flac"), []byte("not audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	final := filepath.Join(root, "out", "Artist - Album")
	extras := PublicationExtras{Sidecars: SidecarResult{Dir: sidecars, Copied: []string{"cover.jpg", "eac.log", "01.flac", publicationFile, "../x.log"}}}
	published, err := PublishTracksWith(staging, final, "job1", []string{"01.flac"}, PublishReplaceDir, extras)
	if err != nil {
		t.Fatal(err)
	}
	if len(published) != 1 {
		t.Fatalf("published=%v", published)
	}
	if data, _ := os.ReadFile(filepath.Join(final, "01.flac")); string(data) != "01.flac" {
		t.Fatalf("track overwritten by sidecar: %q", data)
	}
	for _, name := range []string{"cover.jpg", "eac.log"} {
		if _, err := os.Stat(filepath.Join(final, name)); err != nil {
			t.Fatalf("%s not published: %v", name, err)
		}
	}
	var manifest publicationManifest
	data, err := os.ReadFile(filepath.Join(final, publicationFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manifest.Files, []string{"01.flac"}) || !reflect.DeepEqual(manifest.Sidecars, []string{"cover.jpg", "eac.log"}) {
		t.Fatalf("manifest=%+v", manifest)
	}
}

func TestPublishTracksWithSidecarRenameFailureLeavesNothing(t *testing.T) {
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSidecarFile(t, filepath.Join(staging, "01.flac"), 0, 0o644)
	final := filepath.Join(root, "out", "Album")
	// cover.jpg is listed but missing from staging: the publish must fail whole.
	extras := PublicationExtras{Sidecars: SidecarResult{Dir: filepath.Join(staging, sidecarStagingDir), Copied: []string{"cover.jpg"}}}
	if _, err := PublishTracksWith(staging, final, "job2", []string{"01.flac"}, PublishReplaceDir, extras); err == nil {
		t.Fatal("expected publish failure")
	}
	if _, err := os.Stat(final); !os.IsNotExist(err) {
		t.Fatalf("partial album visible: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "out"))
	if len(entries) != 0 {
		t.Fatalf("leftover publish dir: %v", entries)
	}
}
