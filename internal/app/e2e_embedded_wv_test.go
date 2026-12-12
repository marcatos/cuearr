package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/ffmpeg"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

// syntheticWavPack writes a fake WavPack (wvpk marker, filler, footer-only
// APEv2 tag with a Cuesheet item, optional ID3v1) for detection tests that
// never decode audio.
func syntheticWavPack(t *testing.T, path, key, cue string, id3v1 bool) {
	t.Helper()
	var item bytes.Buffer
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(cue)))
	item.Write(hdr[:])
	item.WriteString(key)
	item.WriteByte(0)
	item.WriteString(cue)
	footer := make([]byte, 32)
	copy(footer, "APETAGEX")
	binary.LittleEndian.PutUint32(footer[8:], 2000)
	binary.LittleEndian.PutUint32(footer[12:], uint32(item.Len()+32))
	binary.LittleEndian.PutUint32(footer[16:], 1)
	var file bytes.Buffer
	file.WriteString("wvpk")
	file.Write(make([]byte, 2048))
	file.Write(item.Bytes())
	file.Write(footer)
	if id3v1 {
		id3 := make([]byte, 128)
		copy(id3, "TAG")
		file.Write(id3)
	}
	if err := os.WriteFile(path, file.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEmbeddedCueWavPackDetection(t *testing.T) {
	ctx := context.Background()

	t.Run("scanner queues the wv itself", func(t *testing.T) {
		root := t.TempDir()
		dir := filepath.Join(root, "WV Album")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		wv := filepath.Join(dir, "album.wv")
		syntheticWavPack(t, wv, "CUESHEET", embeddedCueText, true)
		before := dirNames(t, dir)
		dirs, err := app.ScanAllDirs(ctx, []string{root})
		if err != nil || len(dirs) != 1 || dirs[0] != dir {
			t.Fatalf("walk found %v err=%v", dirs, err)
		}
		plan, err := app.DetectAlbum(ctx, dir, os.ReadFile, listEntries, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if plan.CuePath != wv || plan.ImagePath != wv || len(plan.Tracks) != 3 || plan.Tracks[1].Title != "Second Song" {
			t.Fatalf("plan=%+v", plan)
		}
		store := &fakeJobStore{}
		if _, created, err := app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries); err != nil || !created {
			t.Fatalf("scan created=%v err=%v", created, err)
		}
		if _, created, _ := app.ScanDir(ctx, dir, store, "shntool", os.ReadFile, listEntries); created {
			t.Fatal("rescan must dedup")
		}
		if after := dirNames(t, dir); strings.Join(after, "|") != strings.Join(before, "|") {
			t.Fatalf("watch folder changed: %v -> %v", before, after)
		}
	})

	t.Run("sidecar cue wins", func(t *testing.T) {
		dir := t.TempDir()
		wv := filepath.Join(dir, "album.wv")
		syntheticWavPack(t, wv, "Cuesheet", embeddedCueText, false)
		sidecar := strings.ReplaceAll(embeddedCueText, "original rip name.wav", "album.wv")
		if err := os.WriteFile(filepath.Join(dir, "album.cue"), []byte(sidecar), 0o644); err != nil {
			t.Fatal(err)
		}
		plan, err := app.DetectAlbum(ctx, dir, os.ReadFile, listEntries, nil, nil)
		if err != nil || plan.CuePath != filepath.Join(dir, "album.cue") || plan.ImagePath != wv {
			t.Fatalf("sidecar must win: %+v err=%v", plan, err)
		}
	})

	for name, setup := range map[string]func(dir string){
		"single track": func(dir string) {
			syntheticWavPack(t, filepath.Join(dir, "album.wv"), "Cuesheet", "FILE \"x.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n", false)
		},
		"no cuesheet": func(dir string) {
			syntheticWavPack(t, filepath.Join(dir, "album.wv"), "Artist", "Someone", false)
		},
		"not wavpack": func(dir string) {
			_ = os.WriteFile(filepath.Join(dir, "album.wv"), []byte("garbage that is not a wavpack file"), 0o644)
		},
		"two images": func(dir string) {
			syntheticWavPack(t, filepath.Join(dir, "a.wv"), "Cuesheet", embeddedCueText, false)
			syntheticWavPack(t, filepath.Join(dir, "b.wv"), "Cuesheet", embeddedCueText, false)
		},
	} {
		t.Run(name+" ignored", func(t *testing.T) {
			dir := t.TempDir()
			setup(dir)
			if _, err := app.DetectAlbum(ctx, dir, os.ReadFile, listEntries, nil, nil); !errors.Is(err, domain.ErrImageNotFound) {
				t.Fatalf("err=%v, want ErrImageNotFound", err)
			}
		})
	}
}

// TestE2E_EmbeddedCueWavPackRunJob encodes a real WavPack with wavpack -w
// "Cuesheet=@sheet.cue" and runs the whole job: the sheet lands in staging,
// ffmpeg decodes the image and shntool splits it.
func TestE2E_EmbeddedCueWavPackRunJob(t *testing.T) {
	requireE2EExecutable(t, "wavpack")
	requireE2EExecutable(t, "ffmpeg")
	requireE2EExecutable(t, "shntool")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	watch := filepath.Join(t.TempDir(), "Embedded WV")
	if err := os.MkdirAll(watch, 0o755); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	wav := filepath.Join(work, "album.wav")
	if err := writeSilenceWAV(wav, 6); err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(work, "sheet.cue")
	if err := os.WriteFile(sheet, []byte(embeddedCueText), 0o644); err != nil {
		t.Fatal(err)
	}
	wv := filepath.Join(watch, "album.wv")
	if out, err := exec.Command("wavpack", "-q", "-w", "Cuesheet=@"+sheet, wav, "-o", wv).CombinedOutput(); err != nil {
		e2eUnavailable(t, "wavpack encode: %v %s", err, out)
	}
	before := dirNames(t, watch)
	beforeInfo, _ := os.Stat(wv)

	store := &fakeJobStore{}
	job, created, err := app.ScanDir(ctx, watch, store, "shntool", os.ReadFile, listEntries)
	if err != nil || !created || job.CuePath != wv || job.ImagePath != wv {
		t.Fatalf("scan: job=%+v created=%v err=%v", job, created, err)
	}
	runner := e2eRunner(t)
	runner.Store = store
	runner.Transcoder = ffmpeg.New(e2eExecRunner{}, "ffmpeg")
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil || finished.Status != domain.JobCompleted {
		t.Fatalf("run: status=%q err=%v log=%q", finished.Status, err, finished.Log)
	}
	var tracks []string
	for _, name := range dirNames(t, finished.OutDir) {
		if strings.HasSuffix(name, ".flac") {
			tracks = append(tracks, name)
		}
	}
	want := []string{"01 - First Song.flac", "02 - Second Song.flac", "03 - Third Song.flac"}
	if strings.Join(tracks, "|") != strings.Join(want, "|") {
		t.Fatalf("tracks=%v want %v", tracks, want)
	}
	out, err := exec.Command("metaflac", "--show-tag=ALBUM", "--show-tag=TRACKNUMBER", filepath.Join(finished.OutDir, tracks[2])).Output()
	if err != nil || !strings.Contains(string(out), "ALBUM=Embedded Album") || !strings.Contains(string(out), "TRACKNUMBER=3") {
		t.Fatalf("tags=%q err=%v", out, err)
	}
	if after := dirNames(t, watch); strings.Join(after, "|") != strings.Join(before, "|") {
		t.Fatalf("watch folder changed: %v -> %v", before, after)
	}
	afterInfo, _ := os.Stat(wv)
	if afterInfo.ModTime() != beforeInfo.ModTime() || afterInfo.Size() != beforeInfo.Size() {
		t.Fatal("source WavPack was modified")
	}
}
