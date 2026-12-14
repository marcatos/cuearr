package pcm

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func wav(format uint16, channels, rate, container, valid int, data []byte) []byte {
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	fmtSize := 16
	if format == 0xFFFE {
		fmtSize = 40
	}
	block := channels * container / 8
	b.WriteString("RIFF")
	w(uint32(4 + 8 + fmtSize + 8 + 12 + 8 + len(data)))
	b.WriteString("WAVE")
	b.WriteString("LIST")
	w(uint32(4))
	b.WriteString("INFO")
	b.WriteString("fmt ")
	w(uint32(fmtSize))
	w(format)
	w(uint16(channels))
	w(uint32(rate))
	w(uint32(rate * block))
	w(uint16(block))
	w(uint16(container))
	if format == 0xFFFE {
		w(uint16(22))
		w(uint16(valid))
		w(uint32(3))
		b.Write([]byte{1, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xAA, 0, 0x38, 0x9B, 0x71})
	}
	b.WriteString("data")
	w(uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

func readAll(t *testing.T, path string) []byte {
	t.Helper()
	rc, err := New("flac").OpenPCM(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if err := rc.Close(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWAVStreamsDataChunkOnly(t *testing.T) {
	data := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, wav(1, 2, 44100, 16, 16, data), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, path); !bytes.Equal(got, data) {
		t.Fatalf("got %v", got)
	}
}

func TestWAV8BitIsSigned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, wav(1, 1, 8000, 8, 8, []byte{0x80, 0x00, 0xFF}), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, path); !bytes.Equal(got, []byte{0x00, 0x80, 0x7F}) {
		t.Fatalf("got %v", got)
	}
}

func TestWAV24In32ContainerKeepsValidBytes(t *testing.T) {
	data := []byte{0, 1, 2, 3, 0, 4, 5, 6}
	path := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(path, wav(0xFFFE, 2, 96000, 32, 24, data), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, path); !bytes.Equal(got, []byte{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("got %v", got)
	}
}

func TestFLACDecodeMatchesWAV(t *testing.T) {
	if _, err := exec.LookPath("flac"); err != nil {
		t.Skip("flac not in PATH")
	}
	for _, bits := range []int{16, 24} {
		data := make([]byte, 4410*2*bits/8)
		x := uint32(bits)
		for i := range data {
			x = x*1664525 + 1013904223
			data[i] = byte(x >> 24)
		}
		dir := t.TempDir()
		wavPath := filepath.Join(dir, "a.wav")
		flacPath := filepath.Join(dir, "a.flac")
		if err := os.WriteFile(wavPath, wav(1, 2, 44100, bits, bits, data), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("flac", "-s", "-f", "-o", flacPath, wavPath).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		if got := readAll(t, flacPath); !bytes.Equal(got, data) {
			t.Fatalf("bits=%d FLAC PCM differs from WAV data", bits)
		}
		if got := readAll(t, wavPath); !bytes.Equal(got, data) {
			t.Fatalf("bits=%d WAV PCM differs", bits)
		}
	}
}

func TestFLACDecodeErrorOnClose(t *testing.T) {
	if _, err := exec.LookPath("flac"); err != nil {
		t.Skip("flac not in PATH")
	}
	path := filepath.Join(t.TempDir(), "bad.flac")
	if err := os.WriteFile(path, []byte("not a flac file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	rc, err := New("flac").OpenPCM(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(rc)
	if err := rc.Close(); err == nil {
		t.Fatal("want decode error")
	}
}
