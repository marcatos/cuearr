package ports

import (
	"context"
	"io"
	"time"
)

type FLACInfo struct {
	SampleRate    int
	BitsPerSample int
	Channels      int
	TotalSamples  int64
	Duration      time.Duration // TotalSamples / SampleRate
}

// AudioLayout reads the PCM geometry needed to choose a splitter.
// WAVE_FORMAT_EXTENSIBLE PCM is included. A failed shntool-ready check is not an error here.
type AudioLayout interface {
	Layout(ctx context.Context, path string) (FLACInfo, error)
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

// WAVRewriter copies an extensible PCM WAV to a format-1 WAV shntool can cut.
// Bit depth and sample rate stay the same. 24-bit FLAC is not used: this
// shntool rejects a 24-bit FLAC even though the bytes are a FLAC file.
type WAVRewriter interface {
	RewriteForShntool(ctx context.Context, sourcePath, destPath string) error
}

// FLACEncoder writes one FLAC file for an image that has a single track.
// shntool split discards a lone index at 00:00:00 and then has nothing to cut.
type FLACEncoder interface {
	EncodeFLAC(ctx context.Context, sourcePath, destPath string) error
}

type TrackTags struct {
	Title, Artist, AlbumArtist, Album, TrackNumber, Date string
	// TrackTotal is the number of tracks on this disc. DiscNumber and
	// DiscTotal are empty for a single-disc album; DiscTotal is empty when
	// the number of discs is unknown.
	TrackTotal, DiscNumber, DiscTotal string
}

type FLACTagger interface {
	ApplyTags(ctx context.Context, path string, tags TrackTags) error
}

// PCMReader opens the decoded samples of an audio file as interleaved,
// signed, little-endian PCM bytes. Close reports a decoder failure once the
// stream has been read to EOF.
type PCMReader interface {
	OpenPCM(ctx context.Context, path string) (io.ReadCloser, error)
}
