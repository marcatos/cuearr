package ports

import (
	"context"
	"time"
)

type FLACInfo struct {
	SampleRate   int
	TotalSamples int64
	Duration     time.Duration // TotalSamples / SampleRate
}

type FLACInspector interface {
	Inspect(ctx context.Context, path string) (FLACInfo, error)
}

// AudioTranscoder decodes an image shntool cannot cut (APE, WavPack, extensible WAV) to FLAC.
type AudioTranscoder interface {
	ToFLAC(ctx context.Context, sourcePath, destPath string) error
}

// WAVShntoolProbe reports whether a WAV header is a PCM layout shntool can cut.
// WAVE_FORMAT_EXTENSIBLE returns false without an error.
type WAVShntoolProbe interface {
	ShntoolReady(ctx context.Context, path string) (bool, error)
}

// FLACEncoder writes one FLAC file for an image that has a single track.
// shntool split discards a lone index at 00:00:00 and then has nothing to cut.
type FLACEncoder interface {
	EncodeFLAC(ctx context.Context, sourcePath, destPath string) error
}

type TrackTags struct {
	Title, Artist, AlbumArtist, Album, TrackNumber, Date string
}

type FLACTagger interface {
	ApplyTags(ctx context.Context, path string, tags TrackTags) error
}
