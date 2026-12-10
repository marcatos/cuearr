package domain

import (
	"fmt"
	"strings"
	"unicode"
)

const fileComponentLimit = 80

// TrackFileName is a filesystem-safe FLAC name from a CUE track.
// The track number keeps two tracks with the same title distinct.
func TrackFileName(track CueTrack) string {
	title := SanitizeFileComponent(track.Title)
	if title == "" {
		return fmt.Sprintf("%02d.flac", track.Number)
	}
	return fmt.Sprintf("%02d - %s.flac", track.Number, title)
}

// AlbumDir is the single folder Lidarr's download scanner can parse:
// "Artist - Album" or "Artist - Album (Year)". A nested Artist/Album path
// is parsed as an unknown artist named after the album.
// The bool is false when the caller should keep a collision-safe fallback.
func AlbumDir(sheet CueSheet) (string, bool) {
	artist := SanitizeFileComponent(sheet.Performer)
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
	return cleaned
}
