package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

// sidecarAlbum is a WAV+CUE album folder holding wanted and unwanted sidecars.
func sidecarAlbum(t *testing.T) string {
	t.Helper()
	wav := noiseWAV(44100, 2, 16, 44100*5, 21)
	album := writeAlbum(t, wav, "album.wav", strings.Replace(pcmCue, "IMAGE", "album.wav", 1))
	put := func(name string, size int64, mode os.FileMode) {
		p := filepath.Join(album, name)
		content := name
		switch strings.ToLower(filepath.Ext(name)) {
		case ".jpg", ".jpeg":
			content = "\xff\xd8\xff\xe0" + name
		case ".png":
			content = "\x89PNG\r\n\x1a\n" + name
		}
		if err := os.WriteFile(p, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		if size > 0 {
			if err := os.Truncate(p, size); err != nil {
				t.Fatal(err)
			}
		}
	}
	put("cover.jpg", 0, 0o644)
	put("Folder.PNG", 0, 0o644)
	put("eac.log", 0, 0o644)
	put("disc.accurip", 0, 0o644)
	put(".cover.jpg", 0, 0o644)
	put("run.sh", 0, 0o755)
	put("front.png", app.MaxSidecarArtworkBytes+1, 0o644)
	put("huge.log", app.MaxSidecarLogBytes+1, 0o644)
	if err := os.Mkdir(filepath.Join(album, "Scans"), 0o755); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join("Scans", "cover.png"), 0, 0o644)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(album, "front.jpg")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return album
}

func publishedNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func TestE2E_SidecarsDefaultOffCopiesNothing(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	album := sidecarAlbum(t)
	runner := pcmRunner(&fakeJobStore{}, nil, domain.PregapDrop, nil)
	finished, err := runPCMJob(t, runner, filepath.Join(album, "album.cue"), filepath.Join(album, "album.wav"))
	if err != nil || finished.Status != domain.JobCompleted {
		t.Fatalf("status=%q err=%v log=%q", finished.Status, err, finished.Log)
	}
	for _, name := range publishedNames(t, finished.OutDir) {
		if !strings.HasSuffix(name, ".flac") && name != ".cuearr-publication.json" {
			t.Fatalf("default-off job published sidecar %q", name)
		}
	}
	if strings.Contains(finished.Log, "sidecar") {
		t.Fatalf("default-off log mentions sidecars: %q", finished.Log)
	}
}

func TestE2E_SidecarsEnabledCopiesArtworkAndLogsSafely(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	album := sidecarAlbum(t)
	runner := pcmRunner(&fakeJobStore{}, nil, domain.PregapDrop, nil)
	runner.Settings = func() domain.Settings { return domain.Settings{Pregap: domain.PregapDrop, CopySidecarAssets: true} }
	finished, err := runPCMJob(t, runner, filepath.Join(album, "album.cue"), filepath.Join(album, "album.wav"))
	if err != nil || finished.Status != domain.JobCompleted {
		t.Fatalf("status=%q err=%v log=%q", finished.Status, err, finished.Log)
	}
	tracks := flacTracks(t, finished.OutDir)
	if len(tracks) != 3 {
		t.Fatalf("tracks=%v", tracks)
	}
	var extra []string
	for _, name := range publishedNames(t, finished.OutDir) {
		if !strings.HasSuffix(name, ".flac") && name != ".cuearr-publication.json" {
			extra = append(extra, name)
		}
	}
	want := []string{"Folder.PNG", "cover.jpg", "disc.accurip", "eac.log"}
	if !reflect.DeepEqual(extra, want) {
		t.Fatalf("published sidecars=%v want %v", extra, want)
	}
	for _, name := range want {
		info, err := os.Lstat(filepath.Join(finished.OutDir, name))
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("%s: %v %v", name, info, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(finished.OutDir, ".cuearr-publication.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Files    []string `json:"files"`
		Sidecars []string `json:"sidecars"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Files) != 3 || !reflect.DeepEqual(manifest.Sidecars, want) {
		t.Fatalf("manifest=%s", data)
	}
	for _, line := range []string{"sidecar files copied:", "- cover.jpg", "- eac.log",
		"sidecar skipped: front.png (larger than 25 MiB)", "sidecar skipped: huge.log (larger than 5 MiB)",
		"sidecar skipped: front.jpg (not a regular file)"} {
		if !strings.Contains(finished.Log, line) {
			t.Errorf("job log missing %q:\n%s", line, finished.Log)
		}
	}
	for _, name := range want {
		got, _ := os.ReadFile(filepath.Join(finished.OutDir, name))
		orig, _ := os.ReadFile(filepath.Join(album, name))
		if len(got) == 0 || string(got) != string(orig) {
			t.Fatalf("%s is not byte-identical to the source", name)
		}
	}
	// The source folder is never modified.
	if _, err := os.Stat(filepath.Join(album, "cover.jpg")); err != nil {
		t.Fatalf("source sidecar moved: %v", err)
	}
}
