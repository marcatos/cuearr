package domain

import "strings"

const (
	PregapDrop = "drop"
	PregapKeep = "keep"
)

// WithPregap returns a sheet that includes a track 0 when mode is keep and the
// first INDEX 01 is after the start of the image. Drop leaves the sheet unchanged.
func (s CueSheet) WithPregap(mode string) CueSheet {
	if mode != PregapKeep || len(s.Tracks) == 0 {
		return s
	}
	first := s.Tracks[0]
	if strings.TrimSpace(first.Index01) == "" || strings.TrimSpace(first.Index01) == "00:00:00" {
		return s
	}
	pre := CueTrack{
		Number:    0,
		Disc:      first.Disc,
		Title:     "Pregap",
		Performer: s.Performer,
		Index01:   "00:00:00",
	}
	out := s
	out.Tracks = append([]CueTrack{pre}, s.Tracks...)
	if len(s.Files) > 0 {
		out.Files = append([]CueFile(nil), s.Files...)
		out.Files[0].Tracks = append([]CueTrack{pre}, s.Files[0].Tracks...)
	}
	return out
}

// NeedsTranscode reports images shntool cannot cut directly.
func NeedsTranscode(name string) bool {
	switch strings.ToLower(extension(name)) {
	case ".ape", ".wv", ".wavpack":
		return true
	default:
		return false
	}
}

func extension(name string) string {
	dot := strings.LastIndex(name, ".")
	if dot < 0 {
		return ""
	}
	return name[dot:]
}
