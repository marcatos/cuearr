package domain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// APEv2 tag layout (https://wiki.hydrogenaud.io/index.php?title=APEv2_specification).
const (
	apeFooterLen  = 32
	apeID3v1Len   = 128
	apeVersion2   = 2000
	apeFlagIsHead = 1 << 29
	// apeMaxTagSize bounds how much of a WavPack file Cuearr reads into
	// memory for its APEv2 tag, so a corrupt size field never exhausts RAM.
	apeMaxTagSize = 16 << 20
	// apeMaxItems bounds the item count a footer may claim.
	apeMaxItems = 4096
	// APEv2 item flag bits 1-2 select the value type.
	apeItemTypeMask   = 0x6
	apeItemTypeUTF8   = 0x0
	apeItemTypeBinary = 0x2
)

// ErrNotWavPack means the file does not start with the wvpk block marker.
var ErrNotWavPack = errors.New("not a WavPack file")

// ErrCorruptAPETag means an APEv2 footer was found but its fields or items
// are inconsistent with the file.
var ErrCorruptAPETag = errors.New("corrupt APEv2 tag")

// ReadWavPackEmbeddedCueFile reads the APEv2 tag at the end of a WavPack file
// and returns its "Cuesheet" item (key matched case-insensitively) as
// EmbeddedCue.TagText. Only the trailing tag is read, never the audio.
func ReadWavPackEmbeddedCueFile(path string) (EmbeddedCue, error) {
	file, err := os.Open(path)
	if err != nil {
		return EmbeddedCue{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return EmbeddedCue{}, err
	}
	return ReadWavPackEmbeddedCue(file, info.Size())
}

// ReadWavPackEmbeddedCue parses the APEv2 tag of a WavPack stream of the
// given size. The footer sits at EOF or right before a trailing 128-byte
// ID3v1 tag. A file without an APEv2 tag, or with one that has no Cuesheet
// item, returns ErrNoEmbeddedCue.
func ReadWavPackEmbeddedCue(r io.ReaderAt, size int64) (EmbeddedCue, error) {
	var magic [4]byte
	if size < 4 {
		return EmbeddedCue{}, ErrNotWavPack
	}
	if _, err := r.ReadAt(magic[:], 0); err != nil || string(magic[:]) != "wvpk" {
		return EmbeddedCue{}, ErrNotWavPack
	}
	end := size
	if size >= apeID3v1Len {
		var tag [3]byte
		if _, err := r.ReadAt(tag[:], size-apeID3v1Len); err != nil {
			return EmbeddedCue{}, fmt.Errorf("read ID3v1 marker: %w", err)
		}
		if string(tag[:]) == "TAG" {
			end -= apeID3v1Len
		}
	}
	if end < apeFooterLen+4 {
		return EmbeddedCue{}, ErrNoEmbeddedCue
	}
	var footer [apeFooterLen]byte
	if _, err := r.ReadAt(footer[:], end-apeFooterLen); err != nil {
		return EmbeddedCue{}, fmt.Errorf("read APEv2 footer: %w", err)
	}
	if string(footer[:8]) != "APETAGEX" {
		return EmbeddedCue{}, ErrNoEmbeddedCue
	}
	version := binary.LittleEndian.Uint32(footer[8:])
	tagSize := binary.LittleEndian.Uint32(footer[12:])
	count := binary.LittleEndian.Uint32(footer[16:])
	flags := binary.LittleEndian.Uint32(footer[20:])
	if version != apeVersion2 {
		return EmbeddedCue{}, fmt.Errorf("%w: version %d, want %d", ErrCorruptAPETag, version, apeVersion2)
	}
	if flags&apeFlagIsHead != 0 {
		return EmbeddedCue{}, fmt.Errorf("%w: trailing block is a header, not a footer", ErrCorruptAPETag)
	}
	// tagSize counts the items plus the footer, not the optional header.
	if tagSize < apeFooterLen || tagSize > apeMaxTagSize || int64(tagSize) > end-4 {
		return EmbeddedCue{}, fmt.Errorf("%w: tag size %d out of range", ErrCorruptAPETag, tagSize)
	}
	if count > apeMaxItems {
		return EmbeddedCue{}, fmt.Errorf("%w: %d items", ErrCorruptAPETag, count)
	}
	items := make([]byte, tagSize-apeFooterLen)
	if _, err := r.ReadAt(items, end-int64(tagSize)); err != nil {
		return EmbeddedCue{}, fmt.Errorf("read APEv2 items: %w", err)
	}
	out, err := parseAPEItems(items, count)
	if err != nil {
		return EmbeddedCue{}, err
	}
	if len(out.TagText) == 0 {
		return EmbeddedCue{}, ErrNoEmbeddedCue
	}
	return out, nil
}

func parseAPEItems(data []byte, count uint32) (EmbeddedCue, error) {
	out := EmbeddedCue{Tags: map[string]string{}}
	pos := 0
	for i := uint32(0); i < count; i++ {
		if pos+8 > len(data) {
			return EmbeddedCue{}, fmt.Errorf("%w: item %d header is truncated", ErrCorruptAPETag, i)
		}
		valueLen := int64(binary.LittleEndian.Uint32(data[pos:]))
		itemFlags := binary.LittleEndian.Uint32(data[pos+4:])
		pos += 8
		nul := bytes.IndexByte(data[pos:], 0)
		if nul < 1 || nul > 255 {
			return EmbeddedCue{}, fmt.Errorf("%w: item %d key is invalid", ErrCorruptAPETag, i)
		}
		key := string(data[pos : pos+nul])
		for _, c := range []byte(key) {
			if c < 0x20 || c > 0x7e {
				return EmbeddedCue{}, fmt.Errorf("%w: item %d key is not ASCII", ErrCorruptAPETag, i)
			}
		}
		pos += nul + 1
		if valueLen > int64(len(data)-pos) {
			return EmbeddedCue{}, fmt.Errorf("%w: item %q value is truncated", ErrCorruptAPETag, key)
		}
		value := data[pos : pos+int(valueLen)]
		pos += int(valueLen)
		kind := itemFlags & apeItemTypeMask
		upper := strings.ToUpper(key)
		if upper == "CUESHEET" {
			if out.TagText == nil && apeTextValue(kind, value) && strings.TrimSpace(string(value)) != "" {
				out.TagText = append([]byte(nil), value...)
			}
			continue
		}
		if kind != apeItemTypeUTF8 || !utf8.Valid(value) {
			continue // cover art, external links, non-text values
		}
		if _, seen := out.Tags[upper]; !seen {
			// Multiple APEv2 values are NUL-separated; the first one wins.
			first, _, _ := strings.Cut(string(value), "\x00")
			out.Tags[upper] = first
		}
	}
	return out, nil
}

// apeTextValue accepts a UTF-8 item, or a binary item that is plainly text
// (some taggers mark the Cuesheet binary). Links and reserved types are not.
func apeTextValue(kind uint32, value []byte) bool {
	switch kind {
	case apeItemTypeUTF8:
		return utf8.Valid(value)
	case apeItemTypeBinary:
		return utf8.Valid(value) && bytes.IndexByte(value, 0) < 0
	default:
		return false
	}
}

// ReadEmbeddedCueFile reads the embedded CUE metadata of a FLAC (CUESHEET
// block or Vorbis comment) or WavPack (APEv2 Cuesheet item) image.
func ReadEmbeddedCueFile(path string) (EmbeddedCue, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac":
		return ReadFLACEmbeddedCueFile(path)
	case ".wv":
		return ReadWavPackEmbeddedCueFile(path)
	default:
		return EmbeddedCue{}, fmt.Errorf("%w: %s cannot carry an embedded CUE sheet", ErrImageNotFound, filepath.Base(path))
	}
}
