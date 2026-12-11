package domain

import "fmt"

// SampleSpan is a half-open range of PCM samples [Start, End).
type SampleSpan struct {
	Start int64
	End   int64
}

// CDAudio reports the layout shntool splits on the CUE clock.
// This shntool seeks as 16-bit 44.1 kHz stereo. Every other layout is cut
// from sample offsets instead.
func CDAudio(sampleRate, bitsPerSample, channels int) bool {
	return sampleRate == 44100 && bitsPerSample == 16 && channels == 2
}

// CueIndexSamples converts MM:SS:FF to a sample offset at sampleRate.
// One CUE frame is 1/75 second. The result is exact when the rate is a
// multiple of 75, which covers 44.1, 48, 88.2, 96, and 192 kHz.
func CueIndexSamples(index string, sampleRate int) (int64, error) {
	if sampleRate <= 0 {
		return 0, fmt.Errorf("sample rate must be positive")
	}
	frames, err := cueIndexFrames(index)
	if err != nil {
		return 0, err
	}
	return frames * int64(sampleRate) / cueFramesPerSecond, nil
}

// TrackSampleSpans returns one sample range per track. The last range ends
// at totalSamples.
func TrackSampleSpans(sheet CueSheet, sampleRate int, totalSamples int64) ([]SampleSpan, error) {
	if len(sheet.Tracks) == 0 {
		return nil, fmt.Errorf("cue sheet has no tracks")
	}
	if totalSamples < 0 {
		return nil, fmt.Errorf("total samples must be non-negative")
	}
	starts := make([]int64, len(sheet.Tracks))
	for i, track := range sheet.Tracks {
		if track.Index01 == "" {
			return nil, fmt.Errorf("track %d missing INDEX 01", track.Number)
		}
		start, err := CueIndexSamples(track.Index01, sampleRate)
		if err != nil {
			return nil, fmt.Errorf("track %d INDEX 01: %w", track.Number, err)
		}
		starts[i] = start
	}
	for i := 1; i < len(starts); i++ {
		if starts[i] < starts[i-1] {
			return nil, fmt.Errorf("track INDEX 01 times must be non-decreasing")
		}
	}
	if starts[len(starts)-1] > totalSamples {
		return nil, fmt.Errorf("last INDEX 01 is past the end of the image")
	}
	spans := make([]SampleSpan, len(starts))
	for i := 0; i < len(starts)-1; i++ {
		spans[i] = SampleSpan{Start: starts[i], End: starts[i+1]}
	}
	spans[len(spans)-1] = SampleSpan{Start: starts[len(starts)-1], End: totalSamples}
	for i, span := range spans {
		if span.End <= span.Start {
			return nil, fmt.Errorf("track %d has no samples", sheet.Tracks[i].Number)
		}
	}
	return spans, nil
}
