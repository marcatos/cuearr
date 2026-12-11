package app_test

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/flacsplit"
	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/adapters/splitter/shntool"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func TestE2E_SampleSplitNonCDRates(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	cases := []struct {
		name     string
		rate     int
		bits     int
		channels int
	}{
		{name: "24-96", rate: 96000, bits: 24, channels: 2},
		{name: "24-192", rate: 192000, bits: 24, channels: 2},
		{name: "24-44.1", rate: 44100, bits: 24, channels: 2},
		{name: "16-48", rate: 48000, bits: 16, channels: 2},
		{name: "16-88.2", rate: 88200, bits: 16, channels: 2},
		{name: "mono-16-48", rate: 48000, bits: 16, channels: 1},
		{name: "six-16-48", rate: 48000, bits: 16, channels: 6},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertSampleSplit(t, tc.rate, tc.bits, tc.channels)
		})
	}
}

func assertSampleSplit(t *testing.T, rate, bits, channels int) {
	t.Helper()
	album := t.TempDir()
	var wav []byte
	if bits == 24 || channels > 2 {
		wav = extensiblePCM(rate, channels, bits, 2)
	} else {
		wav = classicWAV(rate, channels, bits, 2)
	}
	if err := os.WriteFile(filepath.Join(album, "album.wav"), wav, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := "PERFORMER \"Cuearr\"\nTITLE \"Rates\"\nFILE \"album.wav\" WAVE\n" +
		"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n" +
		"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:01:00\n"
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "e2e-rate", Fingerprint: "e2e-rate-" + strconv.Itoa(rate),
		CuePath: filepath.Join(album, "album.cue"), ImagePath: filepath.Join(album, "album.wav"),
		Status: domain.JobQueued,
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store:          store,
		Splitter:       &fakeSplitter{err: os.ErrInvalid},
		SampleSplitter: flacsplit.New(e2eExecRunner{}, "flac"),
		Inspector:      metaflac.New(e2eExecRunner{}, "metaflac"),
		WAVInspector:   wavduration.New(nil),
		Tagger:         metaflac.New(e2eExecRunner{}, "metaflac"),
		Preflight:      &fakePreflight{},
		ReadFile:       os.ReadFile,
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run: %v log=%q", err, finished.Log)
	}
	tracks := flacTracks(t, finished.OutDir)
	if len(tracks) != 2 {
		t.Fatalf("tracks=%v", tracks)
	}
	for _, track := range tracks {
		samples := metaflacSamples(t, track)
		if samples != int64(rate) {
			t.Fatalf("%s samples=%d want %d", track, samples, rate)
		}
	}
}

func TestE2E_LastTrackIncludesSamplesThroughEOF(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	album := writeAlbum(t, wavWithSamples(48000, 1, 16, 120000), "album.wav",
		"PERFORMER \"Cuearr\"\nTITLE \"Tail\"\nFILE \"album.wav\" WAVE\n"+
			"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n"+
			"  TRACK 02 AUDIO\n    TITLE \"Rest\"\n    INDEX 01 00:01:00\n")
	out := runSampleJob(t, album, "album.wav", "eof", nil)
	assertTrackSamples(t, out, []int64{48000, 72000})
}

func TestE2E_PregapKeepIsItsOwnTrack(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	album := writeAlbum(t, wavWithSamples(48000, 1, 16, 96000), "album.wav",
		"PERFORMER \"Cuearr\"\nTITLE \"Gap\"\nFILE \"album.wav\" WAVE\n"+
			"  TRACK 01 AUDIO\n    TITLE \"Song\"\n    INDEX 00 00:00:00\n    INDEX 01 00:01:00\n")
	out := runSampleJob(t, album, "album.wav", "pregap", func() domain.Settings {
		return domain.Settings{Pregap: domain.PregapKeep}
	})
	tracks := flacTracks(t, out)
	if len(tracks) != 2 || !strings.Contains(tracks[0], "Pregap") {
		t.Fatalf("tracks=%v", tracks)
	}
	assertTrackSamples(t, out, []int64{48000, 48000})
}

func TestE2E_FLACImagesUseCDAndSamplePaths(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	t.Run("cd-shntool", func(t *testing.T) {
		album := encodeAlbumFLAC(t, classicWAV(44100, 2, 16, 2))
		out := runJob(t, album, "album.flac", "cdflac", shntool.New(e2eExecRunner{}, "shntool"), failSampleSplitter{t}, nil)
		assertTrackSamples(t, out, []int64{44100, 44100})
	})
	t.Run("hires-flac", func(t *testing.T) {
		album := encodeAlbumFLAC(t, extensiblePCM(96000, 2, 24, 2))
		out := runSampleJob(t, album, "album.flac", "hiresflac", nil)
		assertTrackSamples(t, out, []int64{96000, 96000})
	})
}

func writeAlbum(t *testing.T, audio []byte, name, cue string) string {
	t.Helper()
	album := t.TempDir()
	if err := os.WriteFile(filepath.Join(album, name), audio, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	return album
}

func encodeAlbumFLAC(t *testing.T, wav []byte) string {
	t.Helper()
	album := t.TempDir()
	wavPath := filepath.Join(album, "source.wav")
	if err := os.WriteFile(wavPath, wav, 0o644); err != nil {
		t.Fatal(err)
	}
	flacPath := filepath.Join(album, "album.flac")
	if out, err := exec.Command("flac", "-s", "-f", "-o", flacPath, wavPath).CombinedOutput(); err != nil {
		t.Fatalf("flac encode: %v %s", err, out)
	}
	cue := "PERFORMER \"Cuearr\"\nTITLE \"Rates\"\nFILE \"album.flac\" WAVE\n" +
		"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 01 00:00:00\n" +
		"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:01:00\n"
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	return album
}

func wavWithSamples(rate, channels, bits, samples int) []byte {
	block := channels * bits / 8
	dataSize := samples * block
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(rate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(rate*block))
	binary.LittleEndian.PutUint16(buf[32:34], uint16(block))
	binary.LittleEndian.PutUint16(buf[34:36], uint16(bits))
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	return buf
}

func runSampleJob(t *testing.T, album, image, id string, settings func() domain.Settings) string {
	t.Helper()
	return runJob(t, album, image, id, &fakeSplitter{err: os.ErrInvalid}, flacsplit.New(e2eExecRunner{}, "flac"), settings)
}

func runJob(t *testing.T, album, image, id string, splitter ports.Splitter, samples ports.SampleSplitter, settings func() domain.Settings) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "e2e-" + id, Fingerprint: "e2e-" + id,
		CuePath: filepath.Join(album, "album.cue"), ImagePath: filepath.Join(album, image),
		Status: domain.JobQueued,
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, SampleSplitter: samples,
		Inspector:    metaflac.New(e2eExecRunner{}, "metaflac"),
		WAVInspector: wavduration.New(nil),
		Tagger:       metaflac.New(e2eExecRunner{}, "metaflac"),
		Preflight:    &fakePreflight{}, ReadFile: os.ReadFile, Settings: settings,
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run: %v log=%q", err, finished.Log)
	}
	return finished.OutDir
}

type failSampleSplitter struct{ t *testing.T }

func (f failSampleSplitter) SplitSamples(context.Context, string, []domain.SampleSpan, string) (ports.SplitResult, error) {
	f.t.Fatal("sample splitter used on 16-bit 44.1 kHz stereo")
	return ports.SplitResult{}, os.ErrInvalid
}

func flacTracks(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var tracks []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".flac") {
			tracks = append(tracks, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(tracks)
	return tracks
}

func assertTrackSamples(t *testing.T, dir string, want []int64) {
	t.Helper()
	tracks := flacTracks(t, dir)
	if len(tracks) != len(want) {
		t.Fatalf("tracks=%v want %d", tracks, len(want))
	}
	for i, track := range tracks {
		samples := metaflacSamples(t, track)
		if samples != want[i] {
			t.Fatalf("%s samples=%d want %d", track, samples, want[i])
		}
	}
}

func metaflacSamples(t *testing.T, path string) int64 {
	t.Helper()
	out, err := exec.Command("metaflac", "--show-total-samples", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	samples, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

var _ ports.SampleSplitter = flacsplit.New(e2eExecRunner{}, "flac")
