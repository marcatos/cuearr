package domain

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// FLAC metadata block types used for embedded CUE sheets.
const (
	flacBlockStreamInfo    = 0
	flacBlockVorbisComment = 4
	flacBlockCueSheet      = 5
	// flacMaxParsedBlock bounds the blocks Cuearr reads into memory. A FLAC
	// metadata block length is 24 bits, so this is the format maximum.
	flacMaxParsedBlock = 1<<24 - 1
)

// ErrNoEmbeddedCue means a FLAC file has neither a CUESHEET block nor a
// CUESHEET Vorbis comment. It wraps ErrImageNotFound so scanners treat the
// folder like any folder without a CUE sheet.
var ErrNoEmbeddedCue = fmt.Errorf("%w: no embedded CUE sheet", ErrImageNotFound)

// ErrNotFLAC means the file does not start with the fLaC marker.
var ErrNotFLAC = errors.New("not a FLAC file")

// FLACCueIndex is one index point of a CUESHEET block track, in samples
// relative to the track offset.
type FLACCueIndex struct {
	Offset uint64
	Number uint8
}

// FLACCueTrack is one track of a FLAC CUESHEET metadata block.
type FLACCueTrack struct {
	Offset  uint64
	Number  uint8
	Audio   bool
	Indices []FLACCueIndex
}

// FLACCueSheetBlock is the decoded FLAC CUESHEET metadata block.
type FLACCueSheetBlock struct {
	IsCD   bool
	Tracks []FLACCueTrack
}

// EmbeddedCue is what a FLAC file says about its own track layout.
type EmbeddedCue struct {
	SampleRate uint32
	// TagText is the CUESHEET Vorbis comment (foobar2000/EAC), if any.
	TagText []byte
	// Block is the CUESHEET metadata block, if any.
	Block *FLACCueSheetBlock
	// Tags holds the other Vorbis comments, upper-cased keys, first value wins.
	Tags map[string]string
}

// ReadFLACEmbeddedCueFile reads only the metadata blocks of path.
func ReadFLACEmbeddedCueFile(path string) (EmbeddedCue, error) {
	file, err := os.Open(path)
	if err != nil {
		return EmbeddedCue{}, err
	}
	defer file.Close()
	return ReadFLACEmbeddedCue(file)
}

// ReadFLACEmbeddedCue parses FLAC metadata blocks up to the first audio frame.
// Blocks other than STREAMINFO, VORBIS_COMMENT and CUESHEET (pictures,
// padding) are skipped without being read into memory.
func ReadFLACEmbeddedCue(r io.Reader) (EmbeddedCue, error) {
	var magic [4]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil || string(magic[:]) != "fLaC" {
		return EmbeddedCue{}, ErrNotFLAC
	}
	out := EmbeddedCue{Tags: map[string]string{}}
	for {
		var header [4]byte
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return EmbeddedCue{}, fmt.Errorf("read FLAC metadata header: %w", err)
		}
		last := header[0]&0x80 != 0
		kind := header[0] & 0x7f
		length := int64(header[1])<<16 | int64(header[2])<<8 | int64(header[3])
		switch kind {
		case flacBlockStreamInfo, flacBlockVorbisComment, flacBlockCueSheet:
			if length > flacMaxParsedBlock {
				return EmbeddedCue{}, fmt.Errorf("FLAC metadata block too large")
			}
			data := make([]byte, length)
			if _, err := io.ReadFull(r, data); err != nil {
				return EmbeddedCue{}, fmt.Errorf("read FLAC metadata block %d: %w", kind, err)
			}
			if err := out.apply(kind, data); err != nil {
				return EmbeddedCue{}, err
			}
		default:
			if seeker, ok := r.(io.Seeker); ok {
				if _, err := seeker.Seek(length, io.SeekCurrent); err != nil {
					return EmbeddedCue{}, err
				}
			} else if _, err := io.CopyN(io.Discard, r, length); err != nil {
				return EmbeddedCue{}, fmt.Errorf("skip FLAC metadata block %d: %w", kind, err)
			}
		}
		if last {
			return out, nil
		}
	}
}

func (e *EmbeddedCue) apply(kind byte, data []byte) error {
	switch kind {
	case flacBlockStreamInfo:
		if len(data) < 18 {
			return errors.New("FLAC STREAMINFO block is truncated")
		}
		e.SampleRate = uint32(data[10])<<12 | uint32(data[11])<<4 | uint32(data[12])>>4
	case flacBlockVorbisComment:
		return e.parseVorbis(data)
	case flacBlockCueSheet:
		block, err := parseFLACCueSheetBlock(data)
		if err != nil {
			return err
		}
		e.Block = &block
	}
	return nil
}

func (e *EmbeddedCue) parseVorbis(data []byte) error {
	rd := bytes.NewReader(data)
	readString := func() (string, error) {
		var n uint32
		if err := binary.Read(rd, binary.LittleEndian, &n); err != nil {
			return "", err
		}
		if int64(n) > int64(rd.Len()) {
			return "", errors.New("FLAC Vorbis comment is truncated")
		}
		buf := make([]byte, n)
		_, err := io.ReadFull(rd, buf)
		return string(buf), err
	}
	if _, err := readString(); err != nil { // vendor
		return fmt.Errorf("FLAC Vorbis comment: %w", err)
	}
	var count uint32
	if err := binary.Read(rd, binary.LittleEndian, &count); err != nil {
		return fmt.Errorf("FLAC Vorbis comment: %w", err)
	}
	for i := uint32(0); i < count; i++ {
		comment, err := readString()
		if err != nil {
			return fmt.Errorf("FLAC Vorbis comment: %w", err)
		}
		key, value, ok := strings.Cut(comment, "=")
		if !ok {
			continue
		}
		key = strings.ToUpper(strings.TrimSpace(key))
		if key == "CUESHEET" {
			if e.TagText == nil && strings.TrimSpace(value) != "" {
				e.TagText = []byte(value)
			}
			continue
		}
		if _, seen := e.Tags[key]; !seen {
			e.Tags[key] = value
		}
	}
	return nil
}

func parseFLACCueSheetBlock(data []byte) (FLACCueSheetBlock, error) {
	// media catalog (128) + lead-in (8) + flags/reserved (1+258) + track count (1)
	const headerLen = 128 + 8 + 259 + 1
	if len(data) < headerLen {
		return FLACCueSheetBlock{}, errors.New("FLAC CUESHEET block is truncated")
	}
	block := FLACCueSheetBlock{IsCD: data[136]&0x80 != 0}
	count := int(data[headerLen-1])
	pos := headerLen
	for i := 0; i < count; i++ {
		// offset (8) + number (1) + ISRC (12) + flags/reserved (14) + index count (1)
		if pos+36 > len(data) {
			return FLACCueSheetBlock{}, errors.New("FLAC CUESHEET track is truncated")
		}
		track := FLACCueTrack{
			Offset: binary.BigEndian.Uint64(data[pos:]),
			Number: data[pos+8],
			Audio:  data[pos+21]&0x80 == 0,
		}
		indices := int(data[pos+35])
		pos += 36
		for j := 0; j < indices; j++ {
			if pos+12 > len(data) {
				return FLACCueSheetBlock{}, errors.New("FLAC CUESHEET index is truncated")
			}
			track.Indices = append(track.Indices, FLACCueIndex{
				Offset: binary.BigEndian.Uint64(data[pos:]),
				Number: data[pos+8],
			})
			pos += 12
		}
		block.Tracks = append(block.Tracks, track)
	}
	return block, nil
}

var cueFileLine = regexp.MustCompile(`(?im)^[ \t]*FILE[ \t]+.*$`)

// EmbeddedCueSheet returns a CUE sheet for the FLAC named flacName. The
// CUESHEET Vorbis comment wins over the CUESHEET block because only the tag
// carries titles. Every FILE line is rewritten to FILE "<flacName>" WAVE so
// the normal split pipeline reads the right image. The sheet must describe at
// least two audio tracks; a normal single-track FLAC is never an album.
func EmbeddedCueSheet(flacName string, embedded EmbeddedCue) ([]byte, error) {
	if err := SafeImageName(flacName); err != nil {
		return nil, err
	}
	var sheetBytes []byte
	switch {
	case len(embedded.TagText) > 0:
		decoded, _ := DecodeCueBytes(embedded.TagText)
		sheet, err := ParseCue(decoded)
		if err != nil {
			return nil, fmt.Errorf("embedded CUESHEET tag: %w", err)
		}
		if names := uniqueStrings(sheet.ImageNames()); len(names) > 1 {
			return nil, fmt.Errorf("%w: embedded CUESHEET tag names %d files", ErrImageNotFound, len(names))
		}
		line := fmt.Sprintf("FILE %q WAVE", flacName)
		if cueFileLine.Match(decoded) {
			sheetBytes = cueFileLine.ReplaceAllLiteral(decoded, []byte(line))
		} else {
			sheetBytes = append([]byte(line+"\n"), decoded...)
		}
	case embedded.Block != nil:
		built, err := cueFromBlock(flacName, embedded)
		if err != nil {
			return nil, err
		}
		sheetBytes = built
	default:
		return nil, ErrNoEmbeddedCue
	}
	sheet, err := ParseCue(sheetBytes)
	if err != nil {
		return nil, fmt.Errorf("embedded CUE sheet: %w", err)
	}
	if len(sheet.Tracks) < 2 {
		return nil, fmt.Errorf("%w: embedded CUE sheet has %d audio track(s); a single-track image is not split", ErrImageNotFound, len(sheet.Tracks))
	}
	return sheetBytes, nil
}

// cueFromBlock writes a CUE sheet from a FLAC CUESHEET block. Album fields
// come from the Vorbis comments; track titles are not stored in the block.
func cueFromBlock(flacName string, embedded EmbeddedCue) ([]byte, error) {
	if embedded.SampleRate == 0 {
		return nil, errors.New("FLAC CUESHEET block without a sample rate")
	}
	var b strings.Builder
	tags := embedded.Tags
	if v := tags["DATE"]; v != "" {
		fmt.Fprintf(&b, "REM DATE %s\n", strings.TrimSpace(v))
	}
	performer := tags["ALBUMARTIST"]
	if performer == "" {
		performer = tags["ALBUM ARTIST"]
	}
	if performer == "" {
		performer = tags["ARTIST"]
	}
	if performer != "" {
		fmt.Fprintf(&b, "PERFORMER %q\n", performer)
	}
	if v := tags["ALBUM"]; v != "" {
		fmt.Fprintf(&b, "TITLE %q\n", v)
	}
	fmt.Fprintf(&b, "FILE %q WAVE\n", flacName)
	tracks := embedded.Block.Tracks
	written := 0
	for i, track := range tracks {
		// The last track of a CUESHEET block is always the lead-out.
		if i == len(tracks)-1 || track.Number == 170 || track.Number == 255 {
			continue
		}
		if !track.Audio {
			return nil, ErrCueDataTrack
		}
		fmt.Fprintf(&b, "  TRACK %02d AUDIO\n", track.Number)
		fmt.Fprintf(&b, "    TITLE %q\n", fmt.Sprintf("Track %02d", track.Number))
		for _, index := range track.Indices {
			if index.Number > 1 {
				continue
			}
			fmt.Fprintf(&b, "    INDEX %02d %s\n", index.Number, samplesToCueTime(track.Offset+index.Offset, embedded.SampleRate))
		}
		written++
	}
	if written == 0 {
		return nil, ErrNoEmbeddedCue
	}
	return []byte(b.String()), nil
}

// samplesToCueTime converts a sample offset to MM:SS:FF (75 frames per
// second), rounding down to the CD frame.
func samplesToCueTime(samples uint64, rate uint32) string {
	frames := samples * 75 / uint64(rate)
	return fmt.Sprintf("%02d:%02d:%02d", frames/(75*60), (frames/75)%60, frames%75)
}

func uniqueStrings(values []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, v := range values {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}

// IsEmbeddedCuePath reports whether a job's CuePath points at a FLAC or
// WavPack image, which is how jobs for embedded CUE sheets are stored.
func IsEmbeddedCuePath(path string) bool {
	ext := filepath.Ext(path)
	return strings.EqualFold(ext, ".flac") || strings.EqualFold(ext, ".wv")
}

// ReadEmbeddedCueSheet reads the FLAC or WavPack image at path and returns
// its CUE sheet with FILE pointing at the image's base name.
func ReadEmbeddedCueSheet(path string) ([]byte, error) {
	embedded, err := ReadEmbeddedCueFile(path)
	if err != nil {
		return nil, err
	}
	return EmbeddedCueSheet(filepath.Base(path), embedded)
}
