package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

const checkCue = `REM DATE 2001
PERFORMER "Check Artist"
TITLE "Check Album"
FILE "album.wav" WAVE
  TRACK 01 AUDIO
    TITLE "One"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Two"
    INDEX 01 00:03:00
`

// silenceWAVBytes is seconds of 44.1 kHz 16-bit stereo silence.
func silenceWAVBytes(seconds int) []byte {
	data := 44100 * 4 * seconds
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(uint32(36 + data))
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1))
	w(uint16(2))
	w(uint32(44100))
	w(uint32(44100 * 4))
	w(uint16(4))
	w(uint16(16))
	b.WriteString("data")
	w(uint32(data))
	b.Write(make([]byte, data))
	return b.Bytes()
}

func writeAlbum(t *testing.T, cue []byte, audioName string, audio []byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "watch", "album")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if cue != nil {
		if err := os.WriteFile(filepath.Join(dir, "album.cue"), cue, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, audioName), audio, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// treeState records every path, size and mtime under root, to prove check
// wrote nothing.
func treeState(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b.WriteString(path + "|" + info.ModTime().String())
		if !d.IsDir() {
			b.WriteString("|" + strconv.FormatInt(info.Size(), 10))
		}
		b.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func runCheckT(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := runCheck(args, &out, &errb)
	return code, out.String(), errb.String()
}

func checkJSON(t *testing.T, args ...string) (int, CheckReport) {
	t.Helper()
	code, out, stderr := runCheckT(t, append([]string{"--json"}, args...)...)
	var r CheckReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("invalid JSON (%v): %s / %s", err, out, stderr)
	}
	return code, r
}

func TestCheckValidCueAndWAVIsReadOnly(t *testing.T) {
	dir := writeAlbum(t, []byte(checkCue), "album.wav", silenceWAVBytes(6))
	root := filepath.Dir(filepath.Dir(dir))
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	before := treeState(t, root)
	code, text, stderr := runCheckT(t, dir, "--out", out)
	if code != checkExitOK {
		t.Fatalf("exit=%d out=%s err=%s", code, text, stderr)
	}
	for _, want := range []string{"sidecar, utf-8", "Check Artist — Check Album (2001)", "album.wav wav 44100 Hz 16-bit 2 ch 6.00s",
		filepath.Join(out, "Check Artist - Check Album (2001)"), "01 - One.flac  [3.00s]", "02 - Two.flac  [3.00s]", "nothing was written"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
	if stderr != "" {
		t.Fatalf("unexpected stderr: %s", stderr)
	}
	if after := treeState(t, root); after != before {
		t.Fatalf("check changed the filesystem:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestCheckJSONReportAndCuePathArgument(t *testing.T) {
	dir := writeAlbum(t, []byte(strings.Replace(checkCue, "INDEX 01 00:00:00", "INDEX 01 00:00:30", 1)), "album.wav", silenceWAVBytes(6))
	code, r := checkJSON(t, filepath.Join(dir, "album.cue"), "--pregap", "keep")
	if code != checkExitOK || r.Verdict != "would_split" {
		t.Fatalf("exit=%d report=%+v", code, r)
	}
	if r.Path != dir || r.Source != "sidecar" || r.Encoding != "utf-8" || r.Artist != "Check Artist" || r.Album != "Check Album" || r.Date != "2001" {
		t.Fatalf("report=%+v", r)
	}
	if r.AlbumDir != "Check Artist - Check Album (2001)" || r.Pregap != "keep" {
		t.Fatalf("album_dir=%q pregap=%q", r.AlbumDir, r.Pregap)
	}
	if len(r.Tracks) != 3 || r.Tracks[0].File != "00 - Pregap.flac" || r.Tracks[0].Seconds != 0.4 || r.Tracks[2].File != "02 - Two.flac" {
		t.Fatalf("tracks=%+v", r.Tracks)
	}
	if len(r.Images) != 1 || r.Images[0].Seconds != 6 || r.Images[0].SampleRate != 44100 {
		t.Fatalf("images=%+v", r.Images)
	}
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "pregap is kept as track 0") {
		t.Fatalf("warnings=%v", r.Warnings)
	}
}

func TestCheckUTF16BOMSheet(t *testing.T) {
	text := strings.ReplaceAll(strings.Replace(checkCue, "Check Album", "Café Ñandú", 1), "\n", "\r\n")
	units := utf16.Encode([]rune(text))
	raw := []byte{0xFF, 0xFE}
	for _, u := range units {
		raw = binary.LittleEndian.AppendUint16(raw, u)
	}
	dir := writeAlbum(t, raw, "album.wav", silenceWAVBytes(6))
	code, r := checkJSON(t, dir)
	if code != checkExitOK || r.Encoding != "utf-16le-bom" || r.Album != "Café Ñandú" || r.AlbumDir != "Check Artist - Café Ñandú (2001)" {
		t.Fatalf("exit=%d report=%+v", code, r)
	}
}

func TestCheckRejections(t *testing.T) {
	dataTrack := checkCue + "  TRACK 03 MODE1/2352\n    INDEX 01 00:05:00\n"
	pastEnd := strings.Replace(checkCue, "INDEX 01 00:03:00", "INDEX 01 00:30:00", 1)
	outOfOrder := strings.Replace(strings.Replace(checkCue, "INDEX 01 00:00:00", "INDEX 01 00:04:00", 1), "INDEX 01 00:03:00", "INDEX 01 00:02:00", 1)
	utf16NoBOM := []byte{}
	for _, u := range utf16.Encode([]rune(checkCue)) {
		utf16NoBOM = binary.LittleEndian.AppendUint16(utf16NoBOM, u)
	}
	for _, tc := range []struct {
		name, want string
		cue        []byte
		audio      []byte
		audioName  string
	}{
		{"data track", "data track", []byte(dataTrack), silenceWAVBytes(6), "album.wav"},
		{"index past end", "after total audio", []byte(pastEnd), silenceWAVBytes(6), "album.wav"},
		{"index out of order", "non-decreasing", []byte(outOfOrder), silenceWAVBytes(6), "album.wav"},
		{"utf-16 without BOM", "NUL bytes", utf16NoBOM, silenceWAVBytes(6), "album.wav"},
		{"garbage audio", "unknown header", []byte(checkCue), bytes.Repeat([]byte("not audio "), 100), "album.wav"},
		{"missing image", "not an album", []byte(strings.Replace(checkCue, "album.wav", "other.wav", 1)), silenceWAVBytes(6), "album.wav"},
		{"no cue at all", "not an album", nil, silenceWAVBytes(6), "album.wav"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeAlbum(t, tc.cue, tc.audioName, tc.audio)
			before := treeState(t, dir)
			code, r := checkJSON(t, dir)
			if code != checkExitRejected || r.Verdict != "rejected" || !strings.Contains(r.Error, tc.want) {
				t.Fatalf("exit=%d verdict=%s error=%q want %q", code, r.Verdict, r.Error, tc.want)
			}
			if treeState(t, dir) != before {
				t.Fatal("check changed the folder")
			}
			code, text, _ := runCheckT(t, dir)
			if code != checkExitRejected || !strings.Contains(text, "Result:   REJECTED: ") {
				t.Fatalf("text exit=%d: %s", code, text)
			}
		})
	}
}

func TestCheckUsageErrors(t *testing.T) {
	dir := writeAlbum(t, []byte(checkCue), "album.wav", silenceWAVBytes(6))
	for _, args := range [][]string{{}, {dir, dir}, {"--pregap", "maybe", dir}, {"--bogus", dir}} {
		if code, _, stderr := runCheckT(t, args...); code != checkExitUsage || stderr == "" {
			t.Fatalf("%v: exit=%d stderr=%q", args, code, stderr)
		}
	}
	if code, _, _ := runCheckT(t, "-h"); code != checkExitOK {
		t.Fatalf("-h exit=%d", code)
	}
}

func makeEmbeddedFLACForCheck(t *testing.T, mode, cue string) string {
	t.Helper()
	for _, tool := range []string{"flac", "metaflac"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("CUEARR_REQUIRE_SHNTOOL") == "1" {
				t.Fatalf("%s not in PATH", tool)
			}
			t.Skipf("%s not in PATH", tool)
		}
	}
	work := t.TempDir()
	wav := filepath.Join(work, "src.wav")
	if err := os.WriteFile(wav, silenceWAVBytes(6), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "album")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	flacPath := filepath.Join(dir, "album.flac")
	if out, err := exec.Command("flac", "-s", "-f", "-o", flacPath, wav).CombinedOutput(); err != nil {
		t.Fatalf("flac: %v %s", err, out)
	}
	sheet := filepath.Join(work, "sheet.cue")
	if err := os.WriteFile(sheet, []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"--set-tag-from-file=CUESHEET=" + sheet, flacPath}
	if mode == "block" {
		args = []string{"--import-cuesheet-from=" + sheet, "--set-tag=ALBUM=Block Album", "--set-tag=ARTIST=Block Artist", "--set-tag=DATE=1999", flacPath}
	}
	if out, err := exec.Command("metaflac", args...).CombinedOutput(); err != nil {
		t.Fatalf("metaflac: %v %s", err, out)
	}
	return dir
}

func TestCheckEmbeddedCueFLAC(t *testing.T) {
	three := strings.Replace(checkCue, "album.wav", "rip.wav", 1) + "  TRACK 03 AUDIO\n    TITLE \"Three\"\n    INDEX 01 00:04:00\n"
	t.Run("tag", func(t *testing.T) {
		dir := makeEmbeddedFLACForCheck(t, "tag", three)
		before := treeState(t, dir)
		code, r := checkJSON(t, dir)
		if code != checkExitOK || r.Source != "embedded-tag" || r.CuePath != filepath.Join(dir, "album.flac") || r.AlbumDir != "Check Artist - Check Album (2001)" {
			t.Fatalf("exit=%d report=%+v", code, r)
		}
		if len(r.Tracks) != 3 || r.Tracks[2].File != "03 - Three.flac" || r.Tracks[2].Seconds != 2 || r.Images[0].Format != "flac" || r.Images[0].Seconds != 6 {
			t.Fatalf("tracks=%+v images=%+v", r.Tracks, r.Images)
		}
		if treeState(t, dir) != before {
			t.Fatal("check changed the folder")
		}
	})
	t.Run("block", func(t *testing.T) {
		dir := makeEmbeddedFLACForCheck(t, "block", strings.Replace(three, "rip.wav", "album.flac", 1))
		code, r := checkJSON(t, dir)
		if code != checkExitOK || r.Source != "embedded-block" || r.Encoding != "flac-cuesheet-block" || r.AlbumDir != "Block Artist - Block Album (1999)" {
			t.Fatalf("exit=%d report=%+v", code, r)
		}
		if len(r.Tracks) != 3 || r.Tracks[0].File != "01 - Track 01.flac" {
			t.Fatalf("tracks=%+v", r.Tracks)
		}
	})
	t.Run("data track rejected", func(t *testing.T) {
		dir := makeEmbeddedFLACForCheck(t, "tag", checkCue+"  TRACK 03 MODE1/2352\n    INDEX 01 00:05:00\n")
		code, r := checkJSON(t, dir)
		if code != checkExitRejected || !strings.Contains(r.Error, "data track") {
			t.Fatalf("exit=%d report=%+v", code, r)
		}
	})
}
