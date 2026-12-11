package domain

import (
	"fmt"
	"strings"
	"unicode"
)

const fileComponentLimit = 80

const variousArtists = "Various Artists"

// TrackFileName is a filesystem-safe FLAC name from a CUE track.
// The track number keeps two tracks with the same title distinct.
// A disc number, when the CUE sheet has one, is prefixed so disc 2 track 1
// does not collide with disc 1 track 1.
func TrackFileName(track CueTrack) string {
	title := SanitizeFileComponent(track.Title)
	number := fmt.Sprintf("%02d", track.Number)
	if track.Disc > 0 {
		number = fmt.Sprintf("%d-%02d", track.Disc, track.Number)
	}
	if title == "" {
		return number + ".flac"
	}
	return number + " - " + title + ".flac"
}

// AlbumDir is the single folder Lidarr's download scanner can parse:
// "Artist - Album" or "Artist - Album (Year)". A nested Artist/Album path
// is parsed as an unknown artist named after the album. Multiple discs stay
// in that one folder; track names carry the disc number.
// The bool is false when the caller should keep a collision-safe fallback.
func AlbumDir(sheet CueSheet) (string, bool) {
	artist := SanitizeFileComponent(albumArtist(sheet))
	album := SanitizeFileComponent(sheet.Title)
	if artist == "" || album == "" {
		return "", false
	}
	name := artist + " - " + album
	if year := albumYear(sheet.Date); year != "" {
		name += " (" + year + ")"
	}
	return name, true
}

func albumArtist(sheet CueSheet) string {
	if strings.TrimSpace(sheet.Performer) != "" {
		return sheet.Performer
	}
	shared := ""
	seen := false
	for _, track := range sheet.Tracks {
		name := strings.TrimSpace(track.Performer)
		if name == "" {
			continue
		}
		if !seen {
			shared = name
			seen = true
			continue
		}
		if !strings.EqualFold(shared, name) {
			return variousArtists
		}
	}
	return shared
}

func albumYear(date string) string {
	digits := strings.TrimSpace(date)
	if len(digits) < 4 {
		return ""
	}
	year := digits[:4]
	for _, r := range year {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if year < "1000" {
		return ""
	}
	return year
}

// SanitizeFileComponent keeps a single path segment: no separators,
// no control characters, no leading or trailing dots.
func SanitizeFileComponent(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	prevSpace := false
	for _, r := range value {
		switch {
		case r == '/' || r == '\\' || r < 32 || strings.ContainsRune(`:*?"<>|`, r):
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
		case unicode.IsSpace(r):
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
		default:
			b.WriteRune(r)
			prevSpace = false
		}
	}
	cleaned := strings.Trim(b.String(), " .")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	runes := []rune(cleaned)
	if len(runes) > fileComponentLimit {
		cleaned = strings.TrimRight(string(runes[:fileComponentLimit]), " .")
	}
	return avoidReservedName(cleaned)
}

func avoidReservedName(name string) string {
	base, ext := name, ""
	if dot := strings.IndexByte(name, '.'); dot > 0 {
		base, ext = name[:dot], name[dot:]
	}
	switch strings.ToUpper(base) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return base + "_" + ext
	default:
		return name
	}
}
