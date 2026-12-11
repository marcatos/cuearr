package wavduration_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
)

func TestInspect_PCMDuration(t *testing.T) {
	const (
		sampleRate = 44100
		channels   = 2
		bits       = 16
		seconds    = 6
	)
	path := writeWAV(t, pcmWAV(sampleRate, channels, bits, seconds))

	info, err := wavduration.New(nil).Inspect(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.SampleRate != sampleRate {
		t.Fatalf("SampleRate=%d, want %d", info.SampleRate, sampleRate)
	}
	if info.TotalSamples != sampleRate*seconds {
		t.Fatalf("TotalSamples=%d, want %d", info.TotalSamples, sampleRate*seconds)
	}
	if info.Duration != seconds*time.Second {
		t.Fatalf("Duration=%v, want %v", info.Duration, seconds*time.Second)
	}
}

func TestRewriteForShntool_ExtensiblePCM(t *testing.T) {
	src := writeWAV(t, extensiblePCM(8000, 1, 24, 2))
	dest := filepath.Join(t.TempDir(), "decoded.wav")
	if err := wavduration.New(nil).RewriteForShntool(context.Background(), src, dest); err != nil {
		t.Fatal(err)
	}
	ready, err := wavduration.New(nil).ShntoolReady(context.Background(), dest)
	if err != nil || !ready {
		t.Fatalf("ready=%v err=%v", ready, err)
	}
	info, err := wavduration.New(nil).Inspect(context.Background(), dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.SampleRate != 8000 || info.Duration != 2*time.Second {
		t.Fatalf("info=%+v", info)
	}
}

func extensiblePCM(sampleRate, channels, bits, seconds int) []byte {
	block := channels * bits / 8
	dataSize := sampleRate * block * seconds
	fmtChunk := make([]byte, 40)
	binary.LittleEndian.PutUint16(fmtChunk[0:2], 0xFFFE)
	binary.LittleEndian.PutUint16(fmtChunk[2:4], uint16(channels))
	binary.LittleEndian.PutUint32(fmtChunk[4:8], uint32(sampleRate))
	binary.LittleEndian.PutUint32(fmtChunk[8:12], uint32(sampleRate*block))
	binary.LittleEndian.PutUint16(fmtChunk[12:14], uint16(block))
	binary.LittleEndian.PutUint16(fmtChunk[14:16], uint16(bits))
	binary.LittleEndian.PutUint16(fmtChunk[16:18], 22)
	binary.LittleEndian.PutUint16(fmtChunk[18:20], uint16(bits))
	copy(fmtChunk[24:], []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x00, 0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71})
	bodyLen := 4 + 8 + len(fmtChunk) + 8 + dataSize
	buf := make([]byte, 8+bodyLen)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(bodyLen))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], uint32(len(fmtChunk)))
	copy(buf[20:], fmtChunk)
	dataAt := 20 + len(fmtChunk)
	copy(buf[dataAt:dataAt+4], "data")
	binary.LittleEndian.PutUint32(buf[dataAt+4:dataAt+8], uint32(dataSize))
	return buf
}

func TestShntoolReady_ExtensibleWAV(t *testing.T) {
	classic := pcmWAV(44100, 2, 16, 1)
	extensible := append([]byte(nil), classic...)
	binary.LittleEndian.PutUint16(extensible[20:22], 0xFFFE)
	wide := pcmWAV(48000, 2, 32, 1)

	ready, err := wavduration.New(nil).ShntoolReady(context.Background(), writeWAV(t, classic))
	if err != nil || !ready {
		t.Fatalf("classic ready=%v err=%v", ready, err)
	}
	ready, err = wavduration.New(nil).ShntoolReady(context.Background(), writeWAV(t, extensible))
	if err != nil || ready {
		t.Fatalf("extensible ready=%v err=%v", ready, err)
	}
	ready, err = wavduration.New(nil).ShntoolReady(context.Background(), writeWAV(t, wide))
	if err != nil || ready {
		t.Fatalf("32-bit ready=%v err=%v", ready, err)
	}
}

func TestInspect_RejectsNonPCMEncoding(t *testing.T) {
	data := pcmWAV(44100, 2, 16, 1)
	binary.LittleEndian.PutUint16(data[20:22], 3)
	path := writeWAV(t, data)

	_, err := wavduration.New(nil).Inspect(context.Background(), path)
	if err == nil || !strings.Contains(err.Error(), "unsupported WAV encoding") {
		t.Fatalf("err=%v, want unsupported WAV encoding", err)
	}
}

func TestReview_InspectRejectsTruncatedWAVData(t *testing.T) {
	data := pcmWAV(44100, 2, 16, 6)
	// Retain the headers claiming six seconds, but remove the audio payload.
	path := writeWAV(t, data[:44])
	if info, err := wavduration.New(nil).Inspect(context.Background(), path); err == nil {
		t.Fatalf("truncated WAV accepted as %v of audio with %d samples", info.Duration, info.TotalSamples)
	}
}

func TestInspectRejectsChunkOutsideRIFF(t *testing.T) {
	data := pcmWAV(44100, 2, 16, 1)
	binary.LittleEndian.PutUint32(data[40:44], uint32(len(data)))
	if _, err := wavduration.New(nil).Inspect(context.Background(), writeWAV(t, data)); err == nil {
		t.Fatal("accepted data chunk extending beyond RIFF boundary")
	}
}

func writeWAV(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "album.wav")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func pcmWAV(sampleRate, channels, bits, seconds int) []byte {
	blockAlign := channels * bits / 8
	dataSize := sampleRate * blockAlign * seconds
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+dataSize))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate*blockAlign))
	_ = binary.Write(&b, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(dataSize))
	b.Write(make([]byte, dataSize))
	return b.Bytes()
}
