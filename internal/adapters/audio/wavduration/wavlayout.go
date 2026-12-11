package wavduration

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// Layout reads PCM geometry, including WAVE_FORMAT_EXTENSIBLE PCM.
func (i *Inspector) Layout(ctx context.Context, path string) (ports.FLACInfo, error) {
	if err := ctx.Err(); err != nil {
		return ports.FLACInfo{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return ports.FLACInfo{}, fmt.Errorf("open WAV: %w", err)
	}
	defer file.Close()
	return readLayout(file)
}

func readLayout(reader io.ReadSeeker) (ports.FLACInfo, error) {
	var header [12]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return ports.FLACInfo{}, fmt.Errorf("read WAV header: %w", err)
	}
	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return ports.FLACInfo{}, errors.New("invalid WAV RIFF header")
	}
	end, err := reader.Seek(0, io.SeekEnd)
	if err != nil {
		return ports.FLACInfo{}, err
	}
	riffEnd := int64(binary.LittleEndian.Uint32(header[4:8])) + 8
	if riffEnd < 12 || riffEnd > end {
		return ports.FLACInfo{}, errors.New("truncated or invalid WAV RIFF size")
	}
	if _, err := reader.Seek(12, io.SeekStart); err != nil {
		return ports.FLACInfo{}, err
	}

	var rate, channels, bits, block int64
	var dataSize int64 = -1
	var formatFound bool
	for {
		position, err := reader.Seek(0, io.SeekCurrent)
		if err != nil {
			return ports.FLACInfo{}, err
		}
		if position >= riffEnd {
			break
		}
		var chunk [chunkHeader]byte
		if _, err := io.ReadFull(reader, chunk[:]); err != nil {
			return ports.FLACInfo{}, fmt.Errorf("read WAV chunk: %w", err)
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:8]))
		if position+chunkHeader+size > riffEnd {
			return ports.FLACInfo{}, errors.New("truncated WAV chunk data")
		}
		if string(chunk[0:4]) == "fmt " {
			buf := make([]byte, size)
			if _, err := io.ReadFull(reader, buf); err != nil {
				return ports.FLACInfo{}, fmt.Errorf("read WAV format: %w", err)
			}
			parsed, err := pcmFormat(buf)
			if err != nil {
				return ports.FLACInfo{}, err
			}
			rate, channels, bits, block = parsed.rate, parsed.channels, parsed.bits, parsed.block
			formatFound = true
		} else if string(chunk[0:4]) == "data" {
			dataSize = size
			if formatFound {
				break
			}
			if err := skip(reader, size); err != nil {
				return ports.FLACInfo{}, err
			}
		} else if err := skip(reader, size); err != nil {
			return ports.FLACInfo{}, err
		}
		if size%2 != 0 {
			if err := skip(reader, 1); err != nil {
				return ports.FLACInfo{}, err
			}
		}
	}
	if !formatFound {
		return ports.FLACInfo{}, errors.New("WAV fmt chunk not found")
	}
	if dataSize < 0 {
		return ports.FLACInfo{}, errors.New("WAV data chunk not found")
	}
	if dataSize%block != 0 {
		return ports.FLACInfo{}, errors.New("WAV data size is not sample-aligned")
	}
	total := dataSize / block
	return ports.FLACInfo{
		SampleRate:    int(rate),
		BitsPerSample: int(bits),
		Channels:      int(channels),
		TotalSamples:  total,
		Duration:      time.Duration(total) * time.Second / time.Duration(rate),
	}, nil
}

type pcmNumbers struct {
	rate, channels, bits, block int64
}

func pcmFormat(buf []byte) (pcmNumbers, error) {
	if len(buf) < 16 {
		return pcmNumbers{}, errors.New("invalid WAV fmt chunk")
	}
	encoding := binary.LittleEndian.Uint16(buf[0:2])
	channels := int64(binary.LittleEndian.Uint16(buf[2:4]))
	rate := int64(binary.LittleEndian.Uint32(buf[4:8]))
	block := int64(binary.LittleEndian.Uint16(buf[12:14]))
	bits := int64(binary.LittleEndian.Uint16(buf[14:16]))
	if rate <= 0 || block <= 0 || channels <= 0 {
		return pcmNumbers{}, errors.New("invalid WAV sample rate or block alignment")
	}
	switch encoding {
	case pcmEncoding:
	case 0xFFFE:
		if len(buf) < 26 || binary.LittleEndian.Uint16(buf[24:26]) != 1 {
			return pcmNumbers{}, errors.New("extensible WAV is not PCM")
		}
		if !domain.ShntoolCutsWAV(1, int(bits)) {
			return pcmNumbers{}, fmt.Errorf("WAV bit depth %d is not supported", bits)
		}
	default:
		return pcmNumbers{}, fmt.Errorf("unsupported WAV encoding %d", encoding)
	}
	return pcmNumbers{rate: rate, channels: channels, bits: bits, block: block}, nil
}
