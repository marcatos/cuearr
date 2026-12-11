package domain

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type CueFile struct {
	Name   string
	Tracks []CueTrack
}

type CueSheet struct {
	Genre, Date, Performer, Title string
	File                          string
	Tracks                        []CueTrack
	Files                         []CueFile
}

type CueTrack struct {
	Number           int
	Disc             int
	Title, Performer string
	Index00, Index01 string
}

// ErrCueDataTrack rejects sheets with a non-AUDIO track (MODE1/2352, MODE2/2352,
// CDG, ...). Enhanced and mixed-mode CDs carry data, not PCM, in that range.
var ErrCueDataTrack = errors.New("cue sheet has a data track; cuearr splits AUDIO tracks only")

// ErrCueNULBytes rejects sheets that still hold NUL bytes after decoding,
// which is what UTF-16 without a byte order mark looks like.
var ErrCueNULBytes = errors.New("cue sheet contains NUL bytes (UTF-16 without a byte order mark?); save it as UTF-8 or UTF-16 with BOM")

// ParseCue reads a CUE sheet. Only FILE, TRACK, INDEX 00/01, TITLE, PERFORMER,
// REM DATE, REM GENRE and REM DISCNUMBER are used. PREGAP, POSTGAP, ISRC,
// FLAGS, CATALOG, SONGWRITER and INDEX 02+ are ignored: PREGAP and POSTGAP
// describe silence that is not in the audio file.
func ParseCue(data []byte) (CueSheet, error) {
	var sheet CueSheet
	var cur *CueTrack
	var pendingDisc int
	decoded, _ := DecodeCueBytes(data)
	if bytes.IndexByte(decoded, 0) >= 0 {
		return CueSheet{}, ErrCueNULBytes
	}
	// Classic Mac sheets end lines with a lone CR; bufio.Scanner splits on LF only.
	decoded = bytes.ReplaceAll(decoded, []byte("\r\n"), []byte("\n"))
	decoded = bytes.ReplaceAll(decoded, []byte("\r"), []byte("\n"))

	sc := bufio.NewScanner(bytes.NewReader(decoded))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "REM":
			disc, ok, err := parseDiscNumber(fields)
			if err != nil {
				return CueSheet{}, err
			}
			if ok {
				pendingDisc = disc
				continue
			}
			parseREM(&sheet, fields)
		case "PERFORMER":
			if cur != nil {
				cur.Performer = unquoteRest(line, "PERFORMER")
			} else {
				sheet.Performer = unquoteRest(line, "PERFORMER")
			}
		case "TITLE":
			if cur != nil {
				cur.Title = unquoteRest(line, "TITLE")
			} else {
				sheet.Title = unquoteRest(line, "TITLE")
			}
		case "FILE":
			sheet.Files = append(sheet.Files, CueFile{Name: parseCueFile(line)})
			cur = nil
		case "TRACK":
			if len(fields) >= 2 {
				n, err := strconv.Atoi(fields[1])
				if err != nil {
					return CueSheet{}, fmt.Errorf("invalid track number %q", fields[1])
				}
				if len(fields) >= 3 && !strings.EqualFold(fields[2], "AUDIO") {
					return CueSheet{}, fmt.Errorf("%w: track %d is %s", ErrCueDataTrack, n, fields[2])
				}
				if len(sheet.Files) == 0 {
					sheet.Files = append(sheet.Files, CueFile{})
				}
				file := &sheet.Files[len(sheet.Files)-1]
				file.Tracks = append(file.Tracks, CueTrack{Number: n, Disc: pendingDisc})
				cur = &file.Tracks[len(file.Tracks)-1]
			}
		case "INDEX":
			if cur != nil && len(fields) >= 3 {
				idx := fields[1]
				val := fields[2]
				switch idx {
				case "00":
					cur.Index00 = val
				case "01":
					cur.Index01 = val
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return CueSheet{}, err
	}
	return finishCueSheet(sheet), nil
}

func finishCueSheet(sheet CueSheet) CueSheet {
	if len(sheet.Files) > 1 {
		for i := range sheet.Files {
			for j := range sheet.Files[i].Tracks {
				if sheet.Files[i].Tracks[j].Disc == 0 {
					sheet.Files[i].Tracks[j].Disc = i + 1
				}
			}
		}
	}
	if len(sheet.Files) == 0 {
		return sheet
	}
	sheet.File = sheet.Files[0].Name
	tracks := make([]CueTrack, 0)
	for _, file := range sheet.Files {
		tracks = append(tracks, file.Tracks...)
	}
	sheet.Tracks = tracks
	return sheet
}

// FileGroups returns one single-file sheet per FILE entry. Album metadata is copied.
func (s CueSheet) FileGroups() []CueSheet {
	if len(s.Files) == 0 {
		return []CueSheet{s}
	}
	groups := make([]CueSheet, 0, len(s.Files))
	for _, file := range s.Files {
		group := s
		group.Files = nil
		group.File = file.Name
		group.Tracks = append([]CueTrack(nil), file.Tracks...)
		groups = append(groups, group)
	}
	return groups
}

// ImageNames lists FILE names in sheet order.
func (s CueSheet) ImageNames() []string {
	if len(s.Files) == 0 {
		if s.File == "" {
			return nil
		}
		return []string{s.File}
	}
	names := make([]string, 0, len(s.Files))
	for _, file := range s.Files {
		if file.Name != "" {
			names = append(names, file.Name)
		}
	}
	return names
}

// FormatCue writes a single-file sheet that shntool can split.
func FormatCue(sheet CueSheet) []byte {
	var b strings.Builder
	if sheet.Genre != "" {
		fmt.Fprintf(&b, "REM GENRE %q\n", sheet.Genre)
	}
	if sheet.Date != "" {
		fmt.Fprintf(&b, "REM DATE %s\n", sheet.Date)
	}
	if sheet.Performer != "" {
		fmt.Fprintf(&b, "PERFORMER %q\n", sheet.Performer)
	}
	if sheet.Title != "" {
		fmt.Fprintf(&b, "TITLE %q\n", sheet.Title)
	}
	fmt.Fprintf(&b, "FILE %q WAVE\n", sheet.File)
	for _, track := range sheet.Tracks {
		fmt.Fprintf(&b, "  TRACK %02d AUDIO\n", track.Number)
		if track.Title != "" {
			fmt.Fprintf(&b, "    TITLE %q\n", track.Title)
		}
		if track.Performer != "" {
			fmt.Fprintf(&b, "    PERFORMER %q\n", track.Performer)
		}
		if track.Index01 != "" {
			fmt.Fprintf(&b, "    INDEX 01 %s\n", track.Index01)
		}
	}
	return []byte(b.String())
}

func parseCueFile(line string) string {
	rest := strings.TrimSpace(line[len("FILE"):])
	if rest == "" {
		return ""
	}
	if rest[0] != '"' {
		return strings.Fields(rest)[0]
	}
	var value strings.Builder
	for i := 1; i < len(rest); i++ {
		switch rest[i] {
		case '"':
			return value.String()
		case '\\':
			if i+1 < len(rest) && (rest[i+1] == '"' || rest[i+1] == '\\') {
				i++
				value.WriteByte(rest[i])
				continue
			}
			value.WriteByte(rest[i])
		default:
			value.WriteByte(rest[i])
		}
	}
	return value.String()
}

func parseDiscNumber(fields []string) (int, bool, error) {
	if len(fields) < 2 || !strings.EqualFold(fields[1], "DISCNUMBER") {
		return 0, false, nil
	}
	if len(fields) < 3 {
		return 0, true, fmt.Errorf("invalid REM DISCNUMBER")
	}
	raw := strings.Trim(unquoteFields(fields, 2), `"`)
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, true, fmt.Errorf("invalid REM DISCNUMBER %q", raw)
	}
	return n, true, nil
}

func parseREM(sheet *CueSheet, fields []string) {
	if len(fields) < 2 {
		return
	}
	key := strings.ToUpper(fields[1])
	switch key {
	case "GENRE":
		sheet.Genre = unquoteFields(fields, 2)
	case "DATE":
		sheet.Date = unquoteFields(fields, 2)
	}
}

func unquoteRest(line, keyword string) string {
	upper := strings.ToUpper(line)
	idx := strings.Index(upper, strings.ToUpper(keyword))
	if idx < 0 {
		return ""
	}
	rest := strings.TrimSpace(line[idx+len(keyword):])
	return strings.Trim(rest, `"`)
}

func unquoteFields(fields []string, from int) string {
	if from >= len(fields) {
		return ""
	}
	return strings.Trim(strings.Join(fields[from:], " "), `"`)
}
