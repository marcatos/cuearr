package wavduration

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const pcmSubformat = 0x0001

func (i *Inspector) RewriteForShntool(ctx context.Context, sourcePath, destPath string) (err error) {
	start := time.Now()
	i.log.Info("WAV PCM rewrite started", "source", filepath.Base(sourcePath))
	defer func() {
		attrs := []any{"source", filepath.Base(sourcePath), "duration_ms", time.Since(start).Milliseconds()}
		if err != nil {
			attrs = append(attrs, "error", err.Error())
			i.log.Error("WAV PCM rewrite failed", attrs...)
			return
		}
		i.log.Info("WAV PCM rewrite finished", attrs...)
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("open WAV: %w", err)
	}
	defer source.Close()
	layout, err := readExtensiblePCM(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	dest, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create rewritten WAV: %w", err)
	}
	defer dest.Close()
	if err := writeFormat1Header(dest, layout); err != nil {
		return err
	}
	if _, err := source.Seek(layout.dataOff, io.SeekStart); err != nil {
		return fmt.Errorf("seek WAV data: %w", err)
	}
	written, err := io.CopyN(dest, source, layout.dataSize)
	if err != nil {
		return fmt.Errorf("copy WAV data: %w", err)
	}
	i.log.Info("WAV PCM rewrite copied", "bytes", written, "sample_rate", layout.rate, "bits", layout.bits)
	return nil
}

type waveLayout struct {
	channels uint16
	bits     uint16
	rate     uint32
	dataOff  int64
	dataSize int64
}

func readExtensiblePCM(reader io.ReadSeeker) (waveLayout, error) {
	format, channels, rate, bits, extra, err := scanFmt(reader)
	if err != nil {
		return waveLayout{}, err
	}
	if format != 0xFFFE {
		return waveLayout{}, fmt.Errorf("unsupported WAV encoding %d", format)
	}
	if len(extra) < 10 {
		return waveLayout{}, errors.New("extensible WAV fmt chunk is too short")
	}
	if binary.LittleEndian.Uint16(extra[8:10]) != pcmSubformat {
		return waveLayout{}, fmt.Errorf("extensible WAV subformat %d is not PCM", binary.LittleEndian.Uint16(extra[8:10]))
	}
	switch bits {
	case 8, 16, 24:
	default:
		return waveLayout{}, fmt.Errorf("WAV bit depth %d is not supported by shntool", bits)
	}
	dataOff, dataSize, err := findDataChunk(reader)
	if err != nil {
		return waveLayout{}, err
	}
	if dataSize > int64(^uint32(0))-36 {
		return waveLayout{}, errors.New("WAV is too large for a format-1 RIFF header")
	}
	return waveLayout{channels: channels, bits: bits, rate: rate, dataOff: dataOff, dataSize: dataSize}, nil
}

func scanFmt(reader io.ReadSeeker) (format, channels uint16, rate uint32, bits uint16, extra []byte, err error) {
	if _, err = reader.Seek(12, io.SeekStart); err != nil {
		return 0, 0, 0, 0, nil, err
	}
	for {
		var chunk [chunkHeader]byte
		if _, err = io.ReadFull(reader, chunk[:]); err != nil {
			return 0, 0, 0, 0, nil, errors.New("WAV fmt chunk not found")
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:8]))
		if string(chunk[0:4]) != "fmt " {
			if err = skip(reader, size+size%2); err != nil {
				return 0, 0, 0, 0, nil, err
			}
			continue
		}
		buf := make([]byte, size)
		if _, err = io.ReadFull(reader, buf); err != nil {
			return 0, 0, 0, 0, nil, fmt.Errorf("read WAV format: %w", err)
		}
		if len(buf) < 16 {
			return 0, 0, 0, 0, nil, errors.New("invalid WAV fmt chunk")
		}
		format = binary.LittleEndian.Uint16(buf[0:2])
		channels = binary.LittleEndian.Uint16(buf[2:4])
		rate = binary.LittleEndian.Uint32(buf[4:8])
		bits = binary.LittleEndian.Uint16(buf[14:16])
		if len(buf) > 16 {
			extra = buf[16:]
		}
		return format, channels, rate, bits, extra, nil
	}
}

func findDataChunk(reader io.ReadSeeker) (int64, int64, error) {
	if _, err := reader.Seek(12, io.SeekStart); err != nil {
		return 0, 0, err
	}
	for {
		position, err := reader.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, 0, err
		}
		var chunk [chunkHeader]byte
		if _, err := io.ReadFull(reader, chunk[:]); err != nil {
			return 0, 0, errors.New("WAV data chunk not found")
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:8]))
		if string(chunk[0:4]) == "data" {
			return position + chunkHeader, size, nil
		}
		if err := skip(reader, size+size%2); err != nil {
			return 0, 0, err
		}
	}
}

func writeFormat1Header(dest io.Writer, layout waveLayout) error {
	block := uint32(layout.channels) * uint32(layout.bits) / 8
	if block == 0 || layout.rate == 0 {
		return errors.New("invalid WAV sample rate or block alignment")
	}
	header := make([]byte, 44)
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], uint32(36+layout.dataSize))
	copy(header[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1)
	binary.LittleEndian.PutUint16(header[22:24], layout.channels)
	binary.LittleEndian.PutUint32(header[24:28], layout.rate)
	binary.LittleEndian.PutUint32(header[28:32], layout.rate*block)
	binary.LittleEndian.PutUint16(header[32:34], uint16(block))
	binary.LittleEndian.PutUint16(header[34:36], layout.bits)
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], uint32(layout.dataSize))
	_, err := dest.Write(header)
	return err
}
