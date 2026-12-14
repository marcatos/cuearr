package domain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type apeTestItem struct {
	key   string
	value string
	flags uint32
}

func apeTestBlock(count, tagSize, flags uint32) []byte {
	b := make([]byte, 32)
	copy(b, "APETAGEX")
	binary.LittleEndian.PutUint32(b[8:], 2000)
	binary.LittleEndian.PutUint32(b[12:], tagSize)
	binary.LittleEndian.PutUint32(b[16:], count)
	binary.LittleEndian.PutUint32(b[20:], flags)
	return b
}

// apeTestTag builds an APEv2 tag (header + items + footer) the way WavPack's
// wavpack -w and foobar2000 write it.
func apeTestTag(items ...apeTestItem) []byte {
	var body bytes.Buffer
	for _, it := range items {
		var hdr [8]byte
		binary.LittleEndian.PutUint32(hdr[:], uint32(len(it.value)))
		binary.LittleEndian.PutUint32(hdr[4:], it.flags)
		body.Write(hdr[:])
		body.WriteString(it.key)
		body.WriteByte(0)
		body.WriteString(it.value)
	}
	size := uint32(body.Len() + 32)
	n := uint32(len(items))
	var out bytes.Buffer
	out.Write(apeTestBlock(n, size, 1<<31|1<<29))
	out.Write(body.Bytes())
	out.Write(apeTestBlock(n, size, 1<<31))
	return out.Bytes()
}

// apeTestWavPack returns a fake WavPack stream: a wvpk block header, some
// "audio" bytes, then the tag and an optional ID3v1 trailer.
func apeTestWavPack(tag []byte, id3v1 bool) []byte {
	var b bytes.Buffer
	b.WriteString("wvpk")
	b.Write(bytes.Repeat([]byte{0x5a}, 4096))
	b.Write(tag)
	if id3v1 {
		id3 := make([]byte, 128)
		copy(id3, "TAGSome Title")
		b.Write(id3)
	}
	return b.Bytes()
}

const apeTestCue = "PERFORMER \"WV Artist\"\nTITLE \"WV Album\"\nFILE \"rip.wav\" WAVE\n" +
	"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n" +
	"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:02:00\n" +
	"  TRACK 03 AUDIO\n    TITLE \"Three\"\n    INDEX 01 00:04:00\n"

func readAPETest(t *testing.T, data []byte) (EmbeddedCue, error) {
	t.Helper()
	return ReadWavPackEmbeddedCue(bytes.NewReader(data), int64(len(data)))
}

func TestWavPackAPEv2CuesheetExtracted(t *testing.T) {
	for _, tc := range []struct {
		name  string
		key   string
		flags uint32
		id3   bool
	}{
		{"Cuesheet", "Cuesheet", 0, false},
		{"upper case key", "CUESHEET", 0, false},
		{"lower case key", "cuesheet", 0, false},
		{"trailing ID3v1", "Cuesheet", 0, true},
		{"binary text value", "Cuesheet", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tag := apeTestTag(
				apeTestItem{key: "Artist", value: "WV Artist"},
				apeTestItem{key: "Cover Art (Front)", value: "cover.jpg\x00\xff\xd8\xff", flags: 2},
				apeTestItem{key: tc.key, value: apeTestCue, flags: tc.flags},
				apeTestItem{key: "Album", value: "WV Album"},
			)
			got, err := readAPETest(t, apeTestWavPack(tag, tc.id3))
			if err != nil {
				t.Fatal(err)
			}
			if string(got.TagText) != apeTestCue {
				t.Fatalf("TagText=%q", got.TagText)
			}
			if got.Tags["ARTIST"] != "WV Artist" || got.Tags["ALBUM"] != "WV Album" {
				t.Fatalf("tags=%v", got.Tags)
			}
			if _, ok := got.Tags["COVER ART (FRONT)"]; ok {
				t.Fatal("binary cover art must not become a text tag")
			}
			sheet, err := EmbeddedCueSheet("album.wv", got)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(sheet), "FILE \"album.wv\" WAVE") || strings.Contains(string(sheet), "rip.wav") {
				t.Fatalf("FILE not rewritten:\n%s", sheet)
			}
			parsed, err := ParseCue(sheet)
			if err != nil || len(parsed.Tracks) != 3 || parsed.Tracks[2].Title != "Three" {
				t.Fatalf("parsed=%+v err=%v", parsed, err)
			}
		})
	}
}

func TestWavPackAPEv2FooterOnlyTag(t *testing.T) {
	// The header is optional; WavPack itself writes footer-only tags too.
	full := apeTestTag(apeTestItem{key: "Cuesheet", value: apeTestCue})
	footerOnly := full[32:]
	got, err := readAPETest(t, apeTestWavPack(footerOnly, false))
	if err != nil || string(got.TagText) != apeTestCue {
		t.Fatalf("got=%q err=%v", got.TagText, err)
	}
}

func TestWavPackAPEv2NoCuesheet(t *testing.T) {
	for name, data := range map[string][]byte{
		"no tag":           apeTestWavPack(nil, false),
		"no tag with id3":  apeTestWavPack(nil, true),
		"tag without cue":  apeTestWavPack(apeTestTag(apeTestItem{key: "Artist", value: "x"}), false),
		"empty cuesheet":   apeTestWavPack(apeTestTag(apeTestItem{key: "Cuesheet", value: "  \n"}), false),
		"external link":    apeTestWavPack(apeTestTag(apeTestItem{key: "Cuesheet", value: apeTestCue, flags: 4}), false),
		"binary not text":  apeTestWavPack(apeTestTag(apeTestItem{key: "Cuesheet", value: "FILE\x00\x01", flags: 2}), false),
		"invalid utf8 tag": apeTestWavPack(apeTestTag(apeTestItem{key: "Cuesheet", value: "TITLE \xff\xfe"}), false),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := readAPETest(t, data); !errors.Is(err, ErrNoEmbeddedCue) || !errors.Is(err, ErrImageNotFound) {
				t.Fatalf("err=%v, want ErrNoEmbeddedCue", err)
			}
		})
	}
}

func TestWavPackAPEv2CorruptTagsAreBounded(t *testing.T) {
	good := apeTestTag(apeTestItem{key: "Cuesheet", value: apeTestCue})
	footerAt := len(good) - 32
	mutate := func(f func(tag []byte)) []byte {
		tag := append([]byte(nil), good...)
		f(tag)
		return apeTestWavPack(tag, false)
	}
	cases := map[string][]byte{
		"wrong version":     mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+8:], 1000) }),
		"huge size":         mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+12:], 0xfffffff0) }),
		"size past BOF":     mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+12:], uint32(len(good)+8192)) }),
		"size below footer": mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+12:], 8) }),
		"huge count":        mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+16:], 1<<30) }),
		"extra count":       mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+16:], 2) }),
		"footer is header":  mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[footerAt+20:], 1<<31|1<<29) }),
		"value overruns":    mutate(func(tag []byte) { binary.LittleEndian.PutUint32(tag[32:], 0x7fffffff) }),
		"key unterminated": mutate(func(tag []byte) {
			for i := 40; i < footerAt; i++ {
				if tag[i] == 0 {
					tag[i] = 'x'
				}
			}
		}),
		"key not ascii": mutate(func(tag []byte) { tag[40] = 0x01 }),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := readAPETest(t, data)
			if err == nil {
				t.Fatal("corrupt tag accepted")
			}
			if errors.Is(err, ErrNoEmbeddedCue) {
				t.Fatalf("corrupt tag reported as missing: %v", err)
			}
		})
	}
	// A footer cut off by a truncated download is simply "no tag yet".
	truncated := apeTestWavPack(good, false)
	truncated = truncated[:len(truncated)-10]
	if _, err := readAPETest(t, truncated); !errors.Is(err, ErrNoEmbeddedCue) {
		t.Fatalf("truncated footer err=%v", err)
	}
}

func TestWavPackRejectsNonWavPack(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty": nil,
		"flac":  append([]byte("fLaC"), apeTestTag(apeTestItem{key: "Cuesheet", value: apeTestCue})...),
		"short": []byte("wv"),
	} {
		if _, err := readAPETest(t, data); !errors.Is(err, ErrNotWavPack) {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
}

func TestWavPackSingleTrackCueIsNotAnAlbum(t *testing.T) {
	one := "FILE \"x.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"Only\"\n    INDEX 01 00:00:00\n"
	got, err := readAPETest(t, apeTestWavPack(apeTestTag(apeTestItem{key: "Cuesheet", value: one}), false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EmbeddedCueSheet("album.wv", got); !errors.Is(err, ErrImageNotFound) {
		t.Fatalf("single-track WavPack must not be split, err=%v", err)
	}
}

func TestReadEmbeddedCueFileDispatch(t *testing.T) {
	dir := t.TempDir()
	wv := filepath.Join(dir, "Album.WV")
	if err := os.WriteFile(wv, apeTestWavPack(apeTestTag(apeTestItem{key: "CUESHEET", value: apeTestCue}), true), 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsEmbeddedCuePath(wv) || !IsEmbeddedCuePath("a.flac") || IsEmbeddedCuePath("a.ape") || IsEmbeddedCuePath("a.cue") {
		t.Fatal("IsEmbeddedCuePath")
	}
	sheet, err := ReadEmbeddedCueSheet(wv)
	if err != nil || !strings.Contains(string(sheet), "FILE \"Album.WV\" WAVE") {
		t.Fatalf("sheet=%q err=%v", sheet, err)
	}
	ape := filepath.Join(dir, "a.ape")
	_ = os.WriteFile(ape, []byte("MAC "), 0o644)
	if _, err := ReadEmbeddedCueFile(ape); !errors.Is(err, ErrImageNotFound) {
		t.Fatalf("ape err=%v", err)
	}
}

func FuzzReadWavPackEmbeddedCue(f *testing.F) {
	f.Add(apeTestWavPack(apeTestTag(apeTestItem{key: "Cuesheet", value: apeTestCue}), true))
	f.Add([]byte("wvpkAPETAGEX"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ReadWavPackEmbeddedCue(bytes.NewReader(data), int64(len(data)))
	})
}
