package app_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/flacsplit"
	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/pcm"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/adapters/splitter/shntool"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

// noiseWAV is a PCM WAV of seeded pseudo-random samples, so any sample offset
// or dropped sample changes the PCM hash.
func noiseWAV(rate, channels, bits, samples int, seed uint32) []byte {
	buf := wavWithSamples(rate, channels, bits, samples)
	x := seed | 1
	for i := 44; i < len(buf); i++ {
		x = x*1664525 + 1013904223
		buf[i] = byte(x >> 24)
	}
	return buf
}

func pcmRunner(store ports.JobStore, splitter ports.Splitter, mode string, counter *app.PCMMismatchCounter) app.JobRunner {
	cmd := e2eExecRunner{}
	audio := metaflac.New(cmd, "metaflac")
	if splitter == nil {
		splitter = shntool.New(cmd, "shntool")
	}
	return app.JobRunner{
		Store: store, Splitter: splitter, SampleSplitter: flacsplit.New(cmd, "flac"),
		Encoder: audio, Inspector: audio, Tagger: audio, WAVInspector: wavduration.New(nil),
		Preflight: &fakePreflight{}, ReadFile: os.ReadFile,
		Settings: func() domain.Settings { return domain.Settings{Pregap: mode} },
		PCM:      pcm.New("flac"), PCMMismatches: counter,
	}
}

func runPCMJob(t *testing.T, runner app.JobRunner, cuePath, imagePath string) (domain.Job, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	store := runner.Store.(*fakeJobStore)
	job := domain.Job{ID: "pcm-" + filepath.Base(t.Name()), Fingerprint: "pcm-fp", CuePath: cuePath, ImagePath: imagePath, Status: domain.JobQueued}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	return runner.RunJob(ctx, job, t.TempDir(), false)
}

// pcmSHA hashes the PCM of path after skipping skip bytes.
func pcmSHA(t *testing.T, paths []string, skip int64) ([32]byte, int64) {
	t.Helper()
	reader := pcm.New("flac")
	h := sha256.New()
	var total int64
	for i, p := range paths {
		rc, err := reader.OpenPCM(context.Background(), p)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && skip > 0 {
			if _, err := io.CopyN(io.Discard, rc, skip); err != nil {
				t.Fatal(err)
			}
		}
		n, err := io.Copy(h, rc)
		if err != nil {
			t.Fatal(err)
		}
		if err := rc.Close(); err != nil {
			t.Fatal(err)
		}
		total += n
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, total
}

const pcmCue = "PERFORMER \"Cuearr\"\nTITLE \"Bits\"\nFILE \"IMAGE\" WAVE\n" +
	"  TRACK 01 AUDIO\n    TITLE \"One\"\n    INDEX 00 00:00:00\n    INDEX 01 00:01:00\n" +
	"  TRACK 02 AUDIO\n    TITLE \"Two\"\n    INDEX 01 00:02:37\n" +
	"  TRACK 03 AUDIO\n    TITLE \"Three\"\n    INDEX 01 00:03:11\n"

func TestE2E_PCMBitExactAcrossSourcesAndPregap(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	cases := []struct {
		name, image, mode    string
		rate, channels, bits int
		wantTracks           int
		skipSamples          int64
	}{
		{"wav-cd-drop", "album.wav", domain.PregapDrop, 44100, 2, 16, 3, 44100},
		{"wav-cd-keep", "album.wav", domain.PregapKeep, 44100, 2, 16, 4, 0},
		{"flac-cd-drop", "album.flac", domain.PregapDrop, 44100, 2, 16, 3, 44100},
		{"flac-cd-keep", "album.flac", domain.PregapKeep, 44100, 2, 16, 4, 0},
		{"wav-hires-drop", "album.wav", domain.PregapDrop, 96000, 2, 24, 3, 96000},
		{"flac-hires-keep", "album.flac", domain.PregapKeep, 96000, 2, 24, 4, 0},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Not CD-sector aligned on purpose: 5 s plus 123 trailing samples.
			wav := noiseWAV(tc.rate, tc.channels, tc.bits, tc.rate*5+123, uint32(i+7))
			album := writeAlbum(t, wav, "source.wav", strings.Replace(pcmCue, "IMAGE", tc.image, 1))
			image := filepath.Join(album, tc.image)
			if tc.image == "album.flac" {
				if out, err := exec.Command("flac", "-s", "-f", "-o", image, filepath.Join(album, "source.wav")).CombinedOutput(); err != nil {
					t.Fatalf("flac: %v %s", err, out)
				}
			} else if err := os.Rename(filepath.Join(album, "source.wav"), image); err != nil {
				t.Fatal(err)
			}
			counter := &app.PCMMismatchCounter{}
			finished, err := runPCMJob(t, pcmRunner(&fakeJobStore{}, nil, tc.mode, counter), filepath.Join(album, "album.cue"), image)
			if err != nil || finished.Status != domain.JobCompleted {
				t.Fatalf("status=%q err=%v log=%q", finished.Status, err, finished.Log)
			}
			tracks := flacTracks(t, finished.OutDir)
			if len(tracks) != tc.wantTracks {
				t.Fatalf("tracks=%v", tracks)
			}
			frame := int64(tc.channels * tc.bits / 8)
			want, wantN := pcmSHA(t, []string{image}, tc.skipSamples*frame)
			got, gotN := pcmSHA(t, tracks, 0)
			if got != want || gotN != wantN {
				t.Fatalf("independent PCM check: got %d bytes want %d (hash equal=%v)", gotN, wantN, got == want)
			}
			if !strings.Contains(finished.Log, "pcm_verified=true") {
				t.Fatalf("job log has no PCM proof: %q", finished.Log)
			}
			manifest := readPCMManifest(t, finished.OutDir)
			if manifest.PCMSHA256 != hex.EncodeToString(want[:]) {
				t.Fatalf("manifest pcm_sha256=%q, independent hash %x", manifest.PCMSHA256, want)
			}
			if len(manifest.PCMVerified) != 1 || manifest.PCMVerified[0].Source != tc.image || manifest.PCMVerified[0].PCMSHA256 != manifest.PCMSHA256 {
				t.Fatalf("manifest pcm_verified=%+v", manifest.PCMVerified)
			}
			if counter.Load() != 0 {
				t.Fatalf("mismatch counter=%d", counter.Load())
			}
		})
	}
}

func TestE2E_PCMBitExactEmbeddedCueFLAC(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	dir := t.TempDir()
	src := filepath.Join(dir, "src.wav")
	if err := os.WriteFile(src, noiseWAV(44100, 2, 16, 44100*6, 99), 0o644); err != nil {
		t.Fatal(err)
	}
	album := filepath.Join(dir, "Embedded")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	flacPath := filepath.Join(album, "album.flac")
	if out, err := exec.Command("flac", "-s", "-f", "-o", flacPath, src).CombinedOutput(); err != nil {
		t.Fatalf("flac: %v %s", err, out)
	}
	cuePath := filepath.Join(dir, "sheet.cue")
	if err := os.WriteFile(cuePath, []byte(embeddedCueText), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("metaflac", "--import-cuesheet-from="+cuePath, flacPath).CombinedOutput(); err != nil {
		t.Fatalf("metaflac: %v %s", err, out)
	}
	finished, err := runPCMJob(t, pcmRunner(&fakeJobStore{}, nil, domain.PregapDrop, nil), flacPath, flacPath)
	if err != nil || finished.Status != domain.JobCompleted {
		t.Fatalf("status=%q err=%v log=%q", finished.Status, err, finished.Log)
	}
	tracks := flacTracks(t, finished.OutDir)
	want, _ := pcmSHA(t, []string{flacPath}, 0)
	got, _ := pcmSHA(t, tracks, 0)
	if len(tracks) != 3 || got != want {
		t.Fatalf("tracks=%v equal=%v", tracks, got == want)
	}
}

// corruptingSplitter runs the real split, then changes one byte of one sample
// in track 2 and re-encodes it: same sample count and duration, valid FLAC.
type corruptingSplitter struct {
	ports.Splitter
	t *testing.T
}

func (c corruptingSplitter) Split(ctx context.Context, plan domain.SplitPlan, outDir string) (ports.SplitResult, error) {
	res, err := c.Splitter.Split(ctx, plan, outDir)
	if err != nil || len(res.OutputFiles) < 2 {
		return res, err
	}
	flipSample(c.t, res.OutputFiles[len(res.OutputFiles)-2])
	return res, nil
}

func flipSample(t *testing.T, path string) {
	t.Helper()
	raw, err := exec.Command("flac", "-d", "-c", "-s", "--force-raw-format", "--endian=little", "--sign=signed", path).Output()
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	raw[len(raw)/2] ^= 0x01
	rawPath := path + ".raw"
	if err := os.WriteFile(rawPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(rawPath)
	out, err := exec.Command("flac", "-s", "-f", "--force-raw-format", "--endian=little", "--sign=signed",
		"--channels=2", "--bps=16", "--sample-rate=44100", "-o", path, rawPath).CombinedOutput()
	if err != nil {
		t.Fatalf("re-encode: %v %s", err, out)
	}
}

func TestE2E_PCMMismatchFailsBeforePublish(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	wav := noiseWAV(44100, 2, 16, 44100*5, 3)
	album := writeAlbum(t, wav, "album.wav", strings.Replace(pcmCue, "IMAGE", "album.wav", 1))
	image := filepath.Join(album, "album.wav")
	cmd := e2eExecRunner{}
	splitter := corruptingSplitter{Splitter: shntool.New(cmd, "shntool"), t: t}
	counter := &app.PCMMismatchCounter{}
	store := &fakeJobStore{}
	runner := pcmRunner(store, splitter, domain.PregapDrop, counter)
	out := t.TempDir()
	ctx := context.Background()
	job := domain.Job{ID: "pcm-bad", Fingerprint: "pcm-bad", CuePath: filepath.Join(album, "album.cue"), ImagePath: image, Status: domain.JobQueued}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	finished, err := runner.RunJob(ctx, job, out, false)
	if !errors.Is(err, app.ErrPCMMismatch) {
		t.Fatalf("err=%v, want ErrPCMMismatch", err)
	}
	if finished.Status != domain.JobFailed {
		t.Fatalf("status=%q", finished.Status)
	}
	if counter.Load() != 1 {
		t.Fatalf("counter=%d", counter.Load())
	}
	if entries, _ := os.ReadDir(finished.OutDir); len(entries) != 0 {
		t.Fatalf("nothing may be published, found %d entries", len(entries))
	}
	_ = filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(strings.ToLower(p), ".flac") {
			t.Errorf("leftover output %s", p)
		}
		return nil
	})
}

func TestE2E_PCMMismatchSampleSplitHiRes(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	wav := noiseWAV(96000, 2, 24, 96000*4, 11)
	album := writeAlbum(t, wav, "album.wav", strings.Replace(pcmCue, "IMAGE", "album.wav", 1))
	counter := &app.PCMMismatchCounter{}
	runner := pcmRunner(&fakeJobStore{}, &fakeSplitter{err: os.ErrInvalid}, domain.PregapDrop, counter)
	runner.SampleSplitter = corruptingSampleSplitter{inner: flacsplit.New(e2eExecRunner{}, "flac"), t: t}
	_, err := runPCMJob(t, runner, filepath.Join(album, "album.cue"), filepath.Join(album, "album.wav"))
	if !errors.Is(err, app.ErrPCMMismatch) || counter.Load() != 1 {
		t.Fatalf("err=%v counter=%d", err, counter.Load())
	}
}

type corruptingSampleSplitter struct {
	inner ports.SampleSplitter
	t     *testing.T
}

func (c corruptingSampleSplitter) SplitSamples(ctx context.Context, src string, spans []domain.SampleSpan, outDir string) (ports.SplitResult, error) {
	res, err := c.inner.SplitSamples(ctx, src, spans, outDir)
	if err != nil {
		return res, err
	}
	path := res.OutputFiles[0]
	raw, err := exec.Command("flac", "-d", "-c", "-s", "--force-raw-format", "--endian=little", "--sign=signed", path).Output()
	if err != nil {
		c.t.Fatal(err)
	}
	// Swap two adjacent stereo frames: identical sample count and byte multiset.
	frame := 6
	mid := (len(raw) / 2 / frame) * frame
	a := append([]byte(nil), raw[mid:mid+frame]...)
	copy(raw[mid:mid+frame], raw[mid+frame:mid+2*frame])
	copy(raw[mid+frame:mid+2*frame], a)
	rawPath := path + ".raw"
	if err := os.WriteFile(rawPath, raw, 0o644); err != nil {
		c.t.Fatal(err)
	}
	defer os.Remove(rawPath)
	if out, err := exec.Command("flac", "-s", "-f", "--force-raw-format", "--endian=little", "--sign=signed",
		"--channels=2", "--bps=24", "--sample-rate="+strconv.Itoa(96000), "-o", path, rawPath).CombinedOutput(); err != nil {
		c.t.Fatalf("%v %s", err, out)
	}
	return res, nil
}

type pcmManifest struct {
	PCMSHA256   string `json:"pcm_sha256"`
	PCMVerified []struct {
		Source    string `json:"source"`
		PCMSHA256 string `json:"pcm_sha256"`
	} `json:"pcm_verified"`
}

func readPCMManifest(t *testing.T, dir string) pcmManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".cuearr-publication.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m pcmManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestE2E_PCMManifestRecordsEveryMultiFileSource(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "shntool")
	album := t.TempDir()
	for i, name := range []string{"disc1.wav", "disc2.wav"} {
		if err := os.WriteFile(filepath.Join(album, name), noiseWAV(44100, 2, 16, 44100*6, uint32(40+i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cue := "PERFORMER \"Cuearr\"\nTITLE \"Two Sources\"\n" +
		"FILE \"disc1.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"A\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"B\"\n    INDEX 01 00:03:00\n" +
		"FILE \"disc2.wav\" WAVE\n  TRACK 03 AUDIO\n    TITLE \"C\"\n    INDEX 01 00:00:00\n  TRACK 04 AUDIO\n    TITLE \"D\"\n    INDEX 01 00:03:00\n"
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	finished, err := runPCMJob(t, pcmRunner(&fakeJobStore{}, nil, domain.PregapDrop, nil), filepath.Join(album, "album.cue"), filepath.Join(album, "disc1.wav"))
	if err != nil || finished.Status != domain.JobCompleted {
		t.Fatalf("status=%q err=%v log=%q", finished.Status, err, finished.Log)
	}
	manifest := readPCMManifest(t, finished.OutDir)
	if manifest.PCMSHA256 != "" {
		t.Fatalf("multi-source album must not set a single pcm_sha256: %q", manifest.PCMSHA256)
	}
	if len(manifest.PCMVerified) != 2 {
		t.Fatalf("pcm_verified=%+v", manifest.PCMVerified)
	}
	for i, name := range []string{"disc1.wav", "disc2.wav"} {
		want, _ := pcmSHA(t, []string{filepath.Join(album, name)}, 0)
		got := manifest.PCMVerified[i]
		if got.Source != name || got.PCMSHA256 != hex.EncodeToString(want[:]) {
			t.Fatalf("pcm_verified[%d]=%+v want %s %x", i, got, name, want)
		}
	}
}
