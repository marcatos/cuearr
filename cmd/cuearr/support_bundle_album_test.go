package main

import (
	"bytes"
	"encoding/json"
	"github.com/marcatos/cuearr/internal/domain"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSupportBundleAlbumDetailAndMountChecks(t *testing.T) {
	dir := t.TempDir()
	dbPath := seedBundleDB(t, dir)
	outDir := filepath.Join(dir, "out")
	watchOK := filepath.Join(dir, "watch")
	watchMissing := filepath.Join(dir, "missing-watch")
	for _, d := range []string{outDir, watchOK} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CUEARR_OUT_DIR", outDir)
	t.Setenv("CUEARR_WATCH_DIRS", watchOK+", "+watchMissing)
	before := dirListing(t, dir)
	archive := filepath.Join(t.TempDir(), "bundle.tar.gz")
	var stdout, stderr bytes.Buffer
	if code := runSupportBundle([]string{"--db", dbPath, "--out", archive, "--album", "job-a"}, &stdout, &stderr); code != bundleExitOK {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	if after := dirListing(t, dir); strings.Join(after, ",") != strings.Join(before, ",") {
		t.Fatalf("bundle wrote into the data dir: %v -> %v", before, after)
	}
	files := extractBundle(t, archive)
	for name, data := range files {
		for _, s := range bundleSentinels {
			if bytes.Contains(data, []byte(s)) {
				t.Fatalf("%s leaks %q", name, s)
			}
		}
	}

	var album bundleAlbum
	if err := json.Unmarshal(files["album.json"], &album); err != nil {
		t.Fatalf("album.json: %v", err)
	}
	if album.ID != "job-a" || album.Status != "failed" || album.AlbumFolder != "Artist - Album" || album.CueFile != "album.cue" || len(album.Attempts) != 1 {
		t.Fatalf("album.json = %+v", album)
	}
	if len(album.LogTail) != 1 || !strings.Contains(album.LogTail[0], "full log with") {
		t.Fatalf("log tail = %q", album.LogTail)
	}
	if bytes.Contains(files["album.json"], []byte("/watch/Artist - Album")) {
		t.Fatal("album.json keeps an absolute album path")
	}

	var mounts bundleMounts
	if err := json.Unmarshal(files["mounts.json"], &mounts); err != nil {
		t.Fatalf("mounts.json: %v", err)
	}
	byPath := map[string]bundleMount{}
	for _, m := range mounts.Checks {
		byPath[m.Path] = m
	}
	data, out, wOK, wMissing := byPath[dir], byPath[outDir], byPath[watchOK], byPath[watchMissing]
	if data.Role != "data_dir" || !data.Exists || !data.IsDir || out.Role != "out_dir" || !out.Exists || wOK.Role != "watch_dir" || !wOK.Exists {
		t.Fatalf("mount checks = %+v", mounts.Checks)
	}
	if wMissing.Role != "watch_dir" || wMissing.Exists {
		t.Fatalf("missing watch dir = %+v", wMissing)
	}
	if runtime.GOOS != "windows" {
		if data.Writable == nil || !*data.Writable || out.Writable == nil || !*out.Writable || wOK.Readable == nil || !*wOK.Readable {
			t.Fatalf("access flags: data=%+v out=%+v watch=%+v", data, out, wOK)
		}
	}
	if runtime.GOOS == "linux" && (out.FreeBytes == nil || *out.FreeBytes == 0) {
		t.Fatalf("no free space for out_dir: %+v", out)
	}
	if !strings.Contains(strings.Join(mounts.Warnings, "\n"), "watch_dir "+watchMissing+" does not exist") {
		t.Fatalf("warnings = %q", mounts.Warnings)
	}
}

func TestSupportBundleUnknownAlbumFails(t *testing.T) {
	dir := t.TempDir()
	dbPath := seedBundleDB(t, dir)
	archive := filepath.Join(t.TempDir(), "bundle.tar.gz")
	var stdout, stderr bytes.Buffer
	if code := runSupportBundle([]string{"--db", dbPath, "--out", archive, "--album", "no-such-job"}, &stdout, &stderr); code != bundleExitRuntime {
		t.Fatalf("exit=%d", code)
	}
	if !strings.Contains(stderr.String(), "no job with id") {
		t.Fatalf("stderr=%s", stderr.String())
	}
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Fatal("archive created for an unknown album")
	}
}

func TestMountChecksSettingsFallbackAndUnwritableOut(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a non-root user")
	}
	dir := t.TempDir()
	ro := filepath.Join(dir, "ro-out")
	if err := os.Mkdir(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	m := mountChecks(filepath.Join(dir, "cuearr.db"), domainSettingsFor(ro, nil), nil)
	joined := strings.Join(m.Warnings, "\n")
	for _, want := range []string{"out_dir " + ro + " is not writable", "no watch_dirs configured"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("warnings %q lack %q", m.Warnings, want)
		}
	}
}

func domainSettingsFor(out string, watch []string) domain.Settings {
	return domain.Settings{OutDir: out, WatchDirs: watch}
}
