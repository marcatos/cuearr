package domain

import (
	"fmt"
	"path/filepath"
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

// AlbumDir is Artist/Album when both names survive sanitizing.
// The bool is false when the caller should keep a collision-safe fallback.
func AlbumDir(sheet CueSheet) (string, bool) {
	artist := SanitizeFileComponent(sheet.Performer)
	album := SanitizeFileComponent(sheet.Title)
	if artist == "" || album == "" {
		return "", false
	}
	return filepath.Join(artist, album), true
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
