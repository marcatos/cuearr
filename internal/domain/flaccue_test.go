package domain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

type testBlock struct {
	kind byte
	data []byte
}

func buildFLAC(blocks ...testBlock) []byte {
	var b bytes.Buffer
	b.WriteString("fLaC")
	for i, blk := range blocks {
		head := blk.kind
		if i == len(blocks)-1 {
			head |= 0x80
		}
		n := len(blk.data)
		b.Write([]byte{head, byte(n >> 16), byte(n >> 8), byte(n)})
		b.Write(blk.data)
	}
	b.Write([]byte{0xff, 0xf8}) // first audio frame sync, never read
	return b.Bytes()
}

func streamInfo(rate uint32) testBlock {
	data := make([]byte, 34)
	data[10] = byte(rate >> 12)
	data[11] = byte(rate >> 4)
	data[12] = byte(rate<<4) | 0x02
	return testBlock{flacBlockStreamInfo, data}
}

func vorbis(comments ...string) testBlock {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint32(len("test")))
	b.WriteString("test")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(comments)))
	for _, c := range comments {
		_ = binary.Write(&b, binary.LittleEndian, uint32(len(c)))
		b.WriteString(c)
	}
	return testBlock{flacBlockVorbisComment, b.Bytes()}
}

type blockTrack struct {
	offset uint64
	number byte
	data   bool
	index  []FLACCueIndex
}

func cueBlock(tracks ...blockTrack) testBlock {
	var b bytes.Buffer
	b.Write(make([]byte, 128))
	_ = binary.Write(&b, binary.BigEndian, uint64(88200))
	flags := make([]byte, 259)
	flags[0] = 0x80
	b.Write(flags)
	b.WriteByte(byte(len(tracks)))
	for _, tr := range tracks {
		_ = binary.Write(&b, binary.BigEndian, tr.offset)
		b.WriteByte(tr.number)
		b.Write(make([]byte, 12))
		f := make([]byte, 14)
		if tr.data {
			f[0] = 0x80
		}
		b.Write(f)
		b.WriteByte(byte(len(tr.index)))
		for _, ix := range tr.index {
			_ = binary.Write(&b, binary.BigEndian, ix.Offset)
			b.WriteByte(ix.Number)
			b.Write(make([]byte, 3))
		}
	}
	return testBlock{flacBlockCueSheet, b.Bytes()}
}

func TestEmbeddedCueFromBlock(t *testing.T) {
	data := buildFLAC(
		streamInfo(44100),
		testBlock{6, bytes.Repeat([]byte{1}, 5000)}, // PICTURE, skipped
		vorbis("ALBUM=Block Album", "ARTIST=Track Artist", "ALBUMARTIST=Album Artist", "DATE=1999"),
		cueBlock(
			blockTrack{offset: 0, number: 1, index: []FLACCueIndex{{0, 1}}},
			blockTrack{offset: 88200 * 2, number: 2, index: []FLACCueIndex{{0, 0}, {588 * 10, 1}}},
			blockTrack{offset: 44100 * 61, number: 3, index: []FLACCueIndex{{0, 1}}},
			blockTrack{offset: 44100 * 90, number: 170},
		),
	)
	embedded, err := ReadFLACEmbeddedCue(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if embedded.SampleRate != 44100 || embedded.Block == nil || !embedded.Block.IsCD || len(embedded.Block.Tracks) != 4 {
		t.Fatalf("embedded=%+v", embedded)
	}
	sheetBytes, err := EmbeddedCueSheet("album.flac", embedded)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := ParseCue(sheetBytes)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.File != "album.flac" || sheet.Title != "Block Album" || sheet.Performer != "Album Artist" || sheet.Date != "1999" {
		t.Fatalf("sheet=%+v\n%s", sheet, sheetBytes)
	}
	if len(sheet.Tracks) != 3 {
		t.Fatalf("lead-out must be dropped: %d tracks", len(sheet.Tracks))
	}
	want := []struct{ i00, i01 string }{{"", "00:00:00"}, {"00:04:00", "00:04:10"}, {"", "01:01:00"}}
	for i, w := range want {
		if sheet.Tracks[i].Index00 != w.i00 || sheet.Tracks[i].Index01 != w.i01 {
			t.Fatalf("track %d = %+v want %+v", i+1, sheet.Tracks[i], w)
		}
	}
	if sheet.Tracks[0].Title != "Track 01" {
		t.Fatalf("title=%q", sheet.Tracks[0].Title)
	}
}

func TestEmbeddedCueTagWinsAndRewritesFile(t *testing.T) {
	tag := "PERFORMER \"A\"\r\nTITLE \"T\"\r\nFILE \"Some Rip.wav\" WAVE\r\n  TRACK 01 AUDIO\r\n    TITLE \"One\"\r\n    INDEX 01 00:00:00\r\n  TRACK 02 AUDIO\r\n    TITLE \"Two\"\r\n    INDEX 00 00:01:00\r\n    INDEX 01 00:02:00\r\n"
	data := buildFLAC(streamInfo(48000), vorbis("cuesheet="+tag),
		cueBlock(blockTrack{offset: 0, number: 1, index: []FLACCueIndex{{0, 1}}}, blockTrack{offset: 96000, number: 2, index: []FLACCueIndex{{0, 1}}}, blockTrack{offset: 480000, number: 255}))
	embedded, err := ReadFLACEmbeddedCue(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sheetBytes, err := EmbeddedCueSheet("rip.flac", embedded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sheetBytes), "Some Rip.wav") || !strings.Contains(string(sheetBytes), "FILE \"rip.flac\" WAVE") {
		t.Fatalf("FILE not rewritten:\n%s", sheetBytes)
	}
	sheet, _ := ParseCue(sheetBytes)
	if sheet.Tracks[1].Title != "Two" || sheet.Tracks[1].Index00 != "00:01:00" {
		t.Fatalf("tag sheet lost titles or INDEX 00: %+v", sheet.Tracks[1])
	}
}

func TestEmbeddedCueRejections(t *testing.T) {
	cases := map[string]struct {
		blocks []testBlock
		want   error
	}{
		"no cue": {[]testBlock{streamInfo(44100), vorbis("ALBUM=x")}, ErrImageNotFound},
		"single track block": {[]testBlock{streamInfo(44100), cueBlock(
			blockTrack{offset: 0, number: 1, index: []FLACCueIndex{{0, 1}}}, blockTrack{offset: 44100, number: 170})}, ErrImageNotFound},
		"single track tag": {[]testBlock{streamInfo(44100), vorbis("CUESHEET=FILE \"a.wav\" WAVE\n TRACK 01 AUDIO\n INDEX 01 00:00:00\n")}, ErrImageNotFound},
		"data track": {[]testBlock{streamInfo(44100), cueBlock(
			blockTrack{offset: 0, number: 1, index: []FLACCueIndex{{0, 1}}},
			blockTrack{offset: 44100, number: 2, data: true, index: []FLACCueIndex{{0, 1}}},
			blockTrack{offset: 88200, number: 170})}, ErrCueDataTrack},
		"multi file tag": {[]testBlock{streamInfo(44100), vorbis("CUESHEET=FILE \"a.wav\" WAVE\n TRACK 01 AUDIO\n INDEX 01 00:00:00\nFILE \"b.wav\" WAVE\n TRACK 02 AUDIO\n INDEX 01 00:00:00\n")}, ErrImageNotFound},
	}
	for name, tc := range cases {
		embedded, err := ReadFLACEmbeddedCue(bytes.NewReader(buildFLAC(tc.blocks...)))
		if err != nil {
			t.Fatalf("%s: read: %v", name, err)
		}
		if _, err := EmbeddedCueSheet("a.flac", embedded); !errors.Is(err, tc.want) {
			t.Errorf("%s: err=%v want %v", name, err, tc.want)
		}
	}
	if _, err := ReadFLACEmbeddedCue(strings.NewReader("RIFF....")); !errors.Is(err, ErrNotFLAC) {
		t.Fatalf("not flac err=%v", err)
	}
	if _, err := ReadFLACEmbeddedCue(bytes.NewReader([]byte("fLaC\x00\x00"))); err == nil {
		t.Fatal("truncated header accepted")
	}
	if _, err := EmbeddedCueSheet("../x.flac", EmbeddedCue{}); err == nil {
		t.Fatal("unsafe name accepted")
	}
	if !IsEmbeddedCuePath("/a/B.FLAC") || IsEmbeddedCuePath("/a/b.cue") {
		t.Fatal("IsEmbeddedCuePath")
	}
}
