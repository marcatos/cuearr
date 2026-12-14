package domain

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// discMarker finds "CD2", "CD 2", "Disc 2", "Disk-2", "CD 2 of 3", "Disc 2/3"
// in an album title, file name or folder name. The number has one or two
// digits so "CD 2008" (a year) is not a disc.
var discMarker = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(?:cd|disc|disk)[ _.\-]*(\d{1,2})(?:[ _]*(?:of|/)[ _]*(\d{1,2}))?`)

// DetectDiscMarker returns the disc number (and total, 0 when unknown) named
// by a marker in s. A range such as "CD 1-2" or "Disc 1&2" names several
// discs and is not a marker.
func DetectDiscMarker(s string) (disc, total int, ok bool) {
	for _, m := range discMarker.FindAllStringSubmatchIndex(s, -1) {
		end := m[1]
		if end < len(s) {
			next := s[end:]
			trimmed := strings.TrimLeft(next, " ")
			if trimmed != "" && (trimmed[0] == '-' || trimmed[0] == '&' || trimmed[0] == '+' || trimmed[0] == ',') {
				rest := strings.TrimLeft(trimmed[1:], " ")
				if rest != "" && rest[0] >= '0' && rest[0] <= '9' {
					continue
				}
			}
			// "CD12a" or "Disc 2nd" are words, not markers.
			if c := next[0]; (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				continue
			}
		}
		d, _ := strconv.Atoi(s[m[2]:m[3]])
		if d < 1 {
			continue
		}
		t := 0
		if m[4] >= 0 {
			t, _ = strconv.Atoi(s[m[4]:m[5]])
			if t < d {
				t = 0
			}
		}
		return d, t, true
	}
	return 0, 0, false
}

// WithDiscHint fills the disc number of a single-disc sheet from a marker in
// the album TITLE, the CUE (or image) file name, or the name of the folder
// that holds it, in that order. A sheet that already has disc numbers (REM
// DISCNUMBER, or several FILE entries) keeps them; a marker that names the
// same disc only fills a missing disc total. Scanner, "cuearr check" and the
// tagger all load sheets through this so file names, the disc-collision check
// and DISCNUMBER tags agree.
//
// When the sheet ends up with exactly one disc number, a disc marker for that
// same disc at the end of the album TITLE ("Album (CD2)", "Album - Disc 2 of
// 3", "Album [Disk 2]") is dropped from the title, so every disc of a box set
// gets the same ALBUM tag and the same "Artist - Album (Year)" folder.
func (s CueSheet) WithDiscHint(cuePath string) CueSheet {
	out := s.withDiscNumbers(cuePath)
	if discs := sheetDiscNumbers(out); len(discs) == 1 {
		if title, ok := StripAlbumDiscMarker(out.Title, discs[0]); ok {
			out.Title = title
		}
	}
	return out
}

func (s CueSheet) withDiscNumbers(cuePath string) CueSheet {
	if len(s.Tracks) == 0 {
		return s
	}
	candidates := []string{s.Title}
	if cuePath != "" {
		base := filepath.Base(cuePath)
		candidates = append(candidates,
			strings.TrimSuffix(base, filepath.Ext(base)),
			filepath.Base(filepath.Dir(cuePath)),
		)
	}
	disc, total, found := 0, 0, false
	for _, c := range candidates {
		if c == "" || c == "." || c == string(filepath.Separator) {
			continue
		}
		if disc, total, found = DetectDiscMarker(c); found {
			break
		}
	}
	if !found {
		return s
	}
	existing := sheetDiscNumbers(s)
	out := s
	if len(existing) > 0 {
		if len(existing) == 1 && existing[0] == disc && out.DiscTotal == 0 && total >= disc {
			out.DiscTotal = total
		}
		return out
	}
	if len(s.Files) > 1 {
		return s
	}
	out.Tracks = append([]CueTrack(nil), s.Tracks...)
	for i := range out.Tracks {
		out.Tracks[i].Disc = disc
	}
	if len(s.Files) == 1 {
		out.Files = []CueFile{{Name: s.Files[0].Name, Tracks: append([]CueTrack(nil), s.Files[0].Tracks...)}}
		for i := range out.Files[0].Tracks {
			out.Files[0].Tracks[i].Disc = disc
		}
	}
	if out.DiscTotal == 0 && total >= disc {
		out.DiscTotal = total
	}
	return out
}

// titleDiscSuffix matches a disc marker at the very end of an album title,
// optionally in brackets and after a separator: "Album (CD2)", "Album - Disc 2",
// "Album [Disc 2 of 3]", "Album, CD 2/3", "Album CD2".
var titleDiscSuffix = regexp.MustCompile(`(?i)^(.*?)([\s,;:\-–—]*)([(\[{]?)\s*(?:cd|disc|disk)[ _.\-]*(\d{1,2})(?:\s*(?:of|/)\s*\d{1,2})?\s*([)\]}]?)\s*$`)

// StripAlbumDiscMarker removes a trailing marker for disc from an album title.
// It returns false, and the title unchanged, when the title has no trailing
// marker, the marker names another disc, the marker is glued to a word
// ("AlbumCD2"), its brackets do not pair up, or nothing would be left.
func StripAlbumDiscMarker(title string, disc int) (string, bool) {
	m := titleDiscSuffix.FindStringSubmatch(title)
	if m == nil {
		return title, false
	}
	base, sep, open, num, closing := m[1], m[2], m[3], m[4], m[5]
	if n, _ := strconv.Atoi(num); n != disc || n < 1 {
		return title, false
	}
	pairs := map[string]string{"(": ")", "[": "]", "{": "}"}
	if open != "" && closing != pairs[open] || open == "" && closing != "" {
		return title, false
	}
	if sep == "" && open == "" {
		return title, false
	}
	base = strings.TrimRight(base, " \t,;:-–—")
	if strings.TrimSpace(base) == "" {
		return title, false
	}
	return base, true
}

func sheetDiscNumbers(s CueSheet) []int {
	seen := map[int]bool{}
	var discs []int
	for _, t := range s.Tracks {
		if t.Disc > 0 && !seen[t.Disc] {
			seen[t.Disc] = true
			discs = append(discs, t.Disc)
		}
	}
	return discs
}

// DiscTags are the numbering tags Cuearr writes for one track: TRACKTOTAL is
// the number of audio tracks on the track's disc (a kept HTOA pregap, track
// 0, is not counted); DISCNUMBER and DISCTOTAL are empty for a sheet without
// disc numbers, and DISCTOTAL is empty when the total is unknown.
type DiscTags struct {
	TrackTotal, DiscNumber, DiscTotal string
}

// TagsForTrack derives DiscTags for track from sheet.
func (s CueSheet) TagsForTrack(track CueTrack) DiscTags {
	count := 0
	for _, t := range s.Tracks {
		if t.Disc == track.Disc && t.Number > 0 {
			count++
		}
	}
	var tags DiscTags
	if count > 0 {
		tags.TrackTotal = strconv.Itoa(count)
	}
	if track.Disc > 0 {
		tags.DiscNumber = strconv.Itoa(track.Disc)
		if s.DiscTotal >= track.Disc {
			tags.DiscTotal = strconv.Itoa(s.DiscTotal)
		}
	}
	return tags
}
