package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeWavPackWithCue writes a fake WavPack (wvpk marker + footer-only APEv2
// tag with a Cuesheet item and a trailing ID3v1 tag); check never decodes it.
func writeWavPackWithCue(t *testing.T, dir, key, cue string) string {
	t.Helper()
	var item bytes.Buffer
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(cue)))
	item.Write(hdr[:])
	item.WriteString(key + "\x00" + cue)
	footer := make([]byte, 32)
	copy(footer, "APETAGEX")
	binary.LittleEndian.PutUint32(footer[8:], 2000)
	binary.LittleEndian.PutUint32(footer[12:], uint32(item.Len()+32))
	binary.LittleEndian.PutUint32(footer[16:], 1)
	var b bytes.Buffer
	b.WriteString("wvpk")
	b.Write(make([]byte, 1024))
	b.Write(item.Bytes())
	b.Write(footer)
	id3 := make([]byte, 128)
	copy(id3, "TAG")
	b.Write(id3)
	path := filepath.Join(dir, "album.wv")
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckEmbeddedCueWavPack(t *testing.T) {
	three := strings.Replace(checkCue, "album.wav", "rip.wav", 1) + "  TRACK 03 AUDIO\n    TITLE \"Three\"\n    INDEX 01 00:04:00\n"
	t.Run("apev2 cuesheet", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "album")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		wv := writeWavPackWithCue(t, dir, "CUESHEET", three)
		before := treeState(t, dir)
		for _, target := range []string{dir, wv} {
			code, r := checkJSON(t, target)
			if code != checkExitOK || r.Source != "embedded-apev2" || r.CuePath != wv || r.AlbumDir != "Check Artist - Check Album (2001)" {
				t.Fatalf("%s: exit=%d report=%+v", target, code, r)
			}
			if len(r.Tracks) != 3 || r.Tracks[2].File != "03 - Three.flac" || r.Images[0].Format != "wavpack" {
				t.Fatalf("tracks=%+v images=%+v", r.Tracks, r.Images)
			}
		}
		if treeState(t, dir) != before {
			t.Fatal("check changed the folder")
		}
	})
	t.Run("sidecar wins", func(t *testing.T) {
		dir := t.TempDir()
		writeWavPackWithCue(t, dir, "Cuesheet", three)
		if err := os.WriteFile(filepath.Join(dir, "album.cue"), []byte(strings.Replace(checkCue, "album.wav", "album.wv", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		code, r := checkJSON(t, dir)
		if code != checkExitOK || r.Source != "sidecar" || len(r.Tracks) != 2 {
			t.Fatalf("exit=%d report=%+v", code, r)
		}
	})
	t.Run("single track rejected", func(t *testing.T) {
		dir := t.TempDir()
		writeWavPackWithCue(t, dir, "Cuesheet", "FILE \"x.wav\" WAVE\n  TRACK 01 AUDIO\n    INDEX 01 00:00:00\n")
		if code, r := checkJSON(t, dir); code != checkExitRejected {
			t.Fatalf("exit=%d report=%+v", code, r)
		}
	})
	t.Run("no cuesheet rejected", func(t *testing.T) {
		dir := t.TempDir()
		writeWavPackWithCue(t, dir, "Artist", "Nobody")
		if code, r := checkJSON(t, dir); code != checkExitRejected || !strings.Contains(r.Error, "not an album") {
			t.Fatalf("exit=%d report=%+v", code, r)
		}
	})
}
