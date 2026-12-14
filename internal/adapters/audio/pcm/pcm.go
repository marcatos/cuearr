// Package pcm opens the decoded PCM samples of an audio file as a byte stream
// of interleaved, signed, little-endian samples. Split verification hashes
// these streams to prove the published tracks are bit-exact with the image.
package pcm

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Reader decodes FLAC with the flac binary and reads WAV PCM directly.
type Reader struct {
	FLACBin string
}

func New(flacBin string) *Reader {
	if flacBin == "" {
		flacBin = "flac"
	}
	return &Reader{FLACBin: flacBin}
}

// OpenPCM returns the PCM stream of path. Close reports a decoder failure
// when the stream was read to EOF.
func (r *Reader) OpenPCM(ctx context.Context, path string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(path), ".wav") {
		return openWAV(path)
	}
	return r.openFLAC(ctx, path)
}

func (r *Reader) openFLAC(ctx context.Context, path string) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, r.FLACBin, "-d", "-c", "-s",
		"--force-raw-format", "--endian=little", "--sign=signed", path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start flac decoder: %w", err)
	}
	return &procReader{r: stdout, cmd: cmd, cancel: cancel, stderr: stderr}, nil
}

type procReader struct {
	r      io.Reader
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stderr *bytes.Buffer
	eof    bool
	closed bool
}

func (p *procReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if errors.Is(err, io.EOF) {
		p.eof = true
	}
	return n, err
}

func (p *procReader) Close() error {
	if p.closed {
		return nil
	}
	p.closed = true
	if !p.eof {
		// Stopped early on purpose: the decoder's exit status is not meaningful.
		p.cancel()
		_ = p.cmd.Wait()
		return nil
	}
	err := p.cmd.Wait()
	p.cancel()
	if err != nil {
		msg := strings.TrimSpace(p.stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("flac decode failed: %w: %s", err, msg)
	}
	return nil
}

type wavReader struct {
	io.Reader
	f *os.File
}

func (w wavReader) Close() error { return w.f.Close() }

// openWAV streams the data chunk of a PCM or extensible-PCM WAV. 8-bit WAV
// is unsigned and is converted to signed; samples in a wider container are
// trimmed to their valid bytes so the stream matches flac's raw output.
func openWAV(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open WAV: %w", err)
	}
	layout, err := findData(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	var rd io.Reader = io.LimitReader(f, layout.dataSize)
	valid := (layout.bits + 7) / 8
	container := layout.block / layout.channels
	if container != valid {
		rd = &trimReader{src: rd, container: container, valid: valid}
	}
	if layout.bits <= 8 {
		rd = signReader{rd}
	}
	return wavReader{Reader: rd, f: f}, nil
}

type wavLayout struct {
	channels, bits, block int
	dataSize              int64
}

func findData(f *os.File) (wavLayout, error) {
	var header [12]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return wavLayout{}, fmt.Errorf("read WAV header: %w", err)
	}
	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return wavLayout{}, errors.New("invalid WAV RIFF header")
	}
	var out wavLayout
	haveFmt := false
	for {
		var chunk [8]byte
		if _, err := io.ReadFull(f, chunk[:]); err != nil {
			return wavLayout{}, errors.New("WAV data chunk not found")
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:8]))
		switch string(chunk[0:4]) {
		case "fmt ":
			if size < 16 {
				return wavLayout{}, errors.New("invalid WAV fmt chunk")
			}
			buf := make([]byte, size)
			if _, err := io.ReadFull(f, buf); err != nil {
				return wavLayout{}, fmt.Errorf("read WAV format: %w", err)
			}
			encoding := binary.LittleEndian.Uint16(buf[0:2])
			out.channels = int(binary.LittleEndian.Uint16(buf[2:4]))
			out.block = int(binary.LittleEndian.Uint16(buf[12:14]))
			out.bits = int(binary.LittleEndian.Uint16(buf[14:16]))
			if encoding == 0xFFFE && size >= 26 {
				if valid := int(binary.LittleEndian.Uint16(buf[18:20])); valid > 0 {
					out.bits = valid
				}
			} else if encoding != 1 && encoding != 0xFFFE {
				return wavLayout{}, fmt.Errorf("unsupported WAV encoding %d", encoding)
			}
			if out.channels <= 0 || out.block <= 0 || out.block%out.channels != 0 || out.bits <= 0 ||
				(out.bits+7)/8 > out.block/out.channels {
				return wavLayout{}, errors.New("invalid WAV PCM layout")
			}
			haveFmt = true
			if size%2 != 0 {
				if _, err := f.Seek(1, io.SeekCurrent); err != nil {
					return wavLayout{}, err
				}
			}
		case "data":
			if !haveFmt {
				return wavLayout{}, errors.New("WAV data chunk before fmt chunk")
			}
			out.dataSize = size - size%int64(out.block)
			return out, nil
		default:
			if _, err := f.Seek(size+size%2, io.SeekCurrent); err != nil {
				return wavLayout{}, err
			}
		}
	}
}

type signReader struct{ src io.Reader }

func (s signReader) Read(b []byte) (int, error) {
	n, err := s.src.Read(b)
	for i := 0; i < n; i++ {
		b[i] ^= 0x80
	}
	return n, err
}

// trimReader keeps the top valid bytes of each little-endian sample container.
type trimReader struct {
	src              io.Reader
	container, valid int
	pending          []byte
	buf              []byte
}

func (t *trimReader) Read(b []byte) (int, error) {
	for len(t.pending) == 0 {
		if t.buf == nil {
			t.buf = make([]byte, t.container*4096)
		}
		n, err := io.ReadFull(t.src, t.buf)
		n -= n % t.container
		out := make([]byte, 0, n/t.container*t.valid)
		for i := 0; i < n; i += t.container {
			out = append(out, t.buf[i+t.container-t.valid:i+t.container]...)
		}
		t.pending = out
		if len(out) == 0 && err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				err = io.EOF
			}
			return 0, err
		}
	}
	n := copy(b, t.pending)
	t.pending = t.pending[n:]
	return n, nil
}
