package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/audio/ffmpeg"
	"github.com/marcatos/cuearr/internal/adapters/audio/metaflac"
	"github.com/marcatos/cuearr/internal/adapters/audio/wavduration"
	"github.com/marcatos/cuearr/internal/adapters/splitter/shntool"
	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

type e2eExecRunner struct{}

func (e2eExecRunner) Run(ctx context.Context, name string, args ...string) (stdout, stderr string, exitCode int, err error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	exitCode = 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return outBuf.String(), errBuf.String(), -1, runErr
		}
	}
	return outBuf.String(), errBuf.String(), exitCode, nil
}

func e2eAlbumDir(t *testing.T, fixtureDir, imageName string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	dir := filepath.Join(filepath.Dir(file), "..", "..", "testdata", fixtureDir)
	cue := filepath.Join(dir, "album.cue")
	image := filepath.Join(dir, imageName)
	if _, err := os.Stat(cue); err != nil {
		e2eUnavailable(t, "fixture cue missing (%v); run scripts/generate_fixture.sh", err)
	}
	if _, err := os.Stat(image); err != nil {
		e2eUnavailable(t, "fixture image missing (%v); run scripts/generate_fixture.sh or scripts/generate_fixture.ps1", err)
	}
	return dir
}

func e2eUnavailable(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv("CUEARR_REQUIRE_SHNTOOL") == "1" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

func requireE2EExecutable(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		e2eUnavailable(t, "%s not in PATH: %v", name, err)
	}
}

func TestE2E_RunJobSplitsVerifiesAndTagsFixture(t *testing.T) {
	runE2ESplitFixture(t, "e2e_album", "album.flac")
}

func TestE2E_RunJobSplitsWAVSourceToVerifiedFLACs(t *testing.T) {
	runE2ESplitFixture(t, "e2e_album_wav", "album.wav")
}

func runE2ESplitFixture(t *testing.T, fixtureDir, imageName string) {
	t.Helper()
	requireE2EExecutable(t, "shntool")
	requireE2EExecutable(t, "metaflac")
	albumDir := e2eAlbumDir(t, fixtureDir, imageName)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commandRunner := e2eExecRunner{}
	splitter := shntool.New(commandRunner, "shntool")
	if err := splitter.Available(ctx); err != nil {
		e2eUnavailable(t, "shntool not usable: %v", err)
	}
	audio := metaflac.New(commandRunner, "metaflac")
	store := &fakeJobStore{}
	job := domain.Job{
		ID:          "e2e-" + strings.TrimSuffix(imageName, filepath.Ext(imageName)),
		Fingerprint: "e2e-" + strings.TrimSuffix(imageName, filepath.Ext(imageName)),
		CuePath:     filepath.Join(albumDir, "album.cue"),
		ImagePath:   filepath.Join(albumDir, imageName),
		Status:      domain.JobQueued,
		Engine:      splitter.Name(),
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatalf("create e2e job: %v", err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Inspector: audio, Tagger: audio,
		WAVInspector: wavduration.New(nil), Preflight: &fakePreflight{},
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run job: %v (log=%q)", err, finished.Log)
	}
	if finished.Status != domain.JobCompleted {
		t.Fatalf("job status=%q, want %q", finished.Status, domain.JobCompleted)
	}

	entries, err := os.ReadDir(finished.OutDir)
	if err != nil {
		t.Fatalf("read job output: %v", err)
	}
	var tracks []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".flac") {
			tracks = append(tracks, filepath.Join(finished.OutDir, e.Name()))
		}
	}
	if len(tracks) != 2 {
		t.Fatalf("expected exactly 2 track flacs in %s, got %d (log=%q)", finished.OutDir, len(tracks), finished.Log)
	}
	sort.Strings(tracks)
	wantNames := []string{"01 - Track One.flac", "02 - Track Two.flac"}
	for i, track := range tracks {
		if filepath.Base(track) != wantNames[i] {
			t.Fatalf("track %d name=%q want %q", i+1, filepath.Base(track), wantNames[i])
		}
	}
	if filepath.Base(finished.OutDir) != "Cuearr Test - Fixture Album" {
		t.Fatalf("out dir=%q, want Cuearr Test - Fixture Album", finished.OutDir)
	}

	expectedTags := [][5]string{
		{"TITLE=Track One", "ARTIST=Cuearr Test", "ALBUMARTIST=Cuearr Test", "ALBUM=Fixture Album", "TRACKNUMBER=1"},
		{"TITLE=Track Two", "ARTIST=Cuearr Test", "ALBUMARTIST=Cuearr Test", "ALBUM=Fixture Album", "TRACKNUMBER=2"},
	}
	for i, track := range tracks {
		assertExportedTags(t, track, []string{"TRACKTOTAL=2"}, []string{"DISCNUMBER", "DISCTOTAL", "TOTALDISCS"})
		info, inspectErr := audio.Inspect(ctx, track)
		if inspectErr != nil {
			t.Fatalf("inspect track %d: %v", i+1, inspectErr)
		}
		delta := info.Duration - 3*time.Second
		if delta < 0 {
			delta = -delta
		}
		if delta > 100*time.Millisecond {
			t.Errorf("track %d duration=%v, want 3s ±100ms", i+1, info.Duration)
		}
		for _, expected := range expectedTags[i] {
			field := strings.SplitN(expected, "=", 2)[0]
			stdout, stderr, exitCode, runErr := commandRunner.Run(ctx, "metaflac", "--show-tag="+field, track)
			if runErr != nil || exitCode != 0 {
				t.Fatalf("read %s tag from track %d: err=%v exit=%d stderr=%q", field, i+1, runErr, exitCode, stderr)
			}
			if got := strings.TrimSpace(stdout); got != expected {
				t.Errorf("track %d %s tag=%q, want %q", i+1, field, got, expected)
			}
		}
	}
}

func TestE2E_RunJobSplitsTwoFileCue(t *testing.T) {
	requireE2EExecutable(t, "shntool")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "flac")
	album := t.TempDir()
	for _, name := range []string{"disc1.wav", "disc2.wav"} {
		if err := writeSilenceWAV(filepath.Join(album, name), 6); err != nil {
			t.Fatal(err)
		}
	}
	cue := `PERFORMER "Cuearr Test"
TITLE "Two File Album"
FILE "disc1.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Disc One A"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Disc One B"
    INDEX 01 00:03:00
FILE "disc2.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Disc Two A"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Disc Two B"
    INDEX 01 00:03:00
`
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	commandRunner := e2eExecRunner{}
	splitter := shntool.New(commandRunner, "shntool")
	if err := splitter.Available(ctx); err != nil {
		e2eUnavailable(t, "shntool not usable: %v", err)
	}
	audio := metaflac.New(commandRunner, "metaflac")
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "e2e-two-file", Fingerprint: "e2e-two-file",
		CuePath: filepath.Join(album, "album.cue"), ImagePath: filepath.Join(album, "disc1.wav"),
		Status: domain.JobQueued, Engine: splitter.Name(),
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Inspector: audio, Tagger: audio,
		WAVInspector: wavduration.New(nil), Preflight: &fakePreflight{},
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run job: %v (log=%q)", err, finished.Log)
	}
	if finished.Status != domain.JobCompleted {
		t.Fatalf("status=%q log=%q", finished.Status, finished.Log)
	}
	if filepath.Base(finished.OutDir) != "Cuearr Test - Two File Album" {
		t.Fatalf("out dir=%q", finished.OutDir)
	}
	entries, err := os.ReadDir(finished.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(strings.ToLower(entry.Name()), ".flac") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	want := []string{
		"1-01 - Disc One A.flac",
		"1-02 - Disc One B.flac",
		"2-01 - Disc Two A.flac",
		"2-02 - Disc Two B.flac",
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("files=%v log=%q", names, finished.Log)
	}
	wantTags := map[string][]string{
		"1-01 - Disc One A.flac": {"TRACKNUMBER=1", "TRACKTOTAL=2", "DISCNUMBER=1", "DISCTOTAL=2", "TOTALDISCS=2"},
		"2-02 - Disc Two B.flac": {"TRACKNUMBER=2", "TRACKTOTAL=2", "DISCNUMBER=2", "DISCTOTAL=2", "TOTALDISCS=2"},
	}
	for name, tags := range wantTags {
		assertExportedTags(t, filepath.Join(finished.OutDir, name), tags, nil)
	}
}

// assertExportedTags reads every Vorbis comment with metaflac
// --export-tags-to=- and checks the wanted lines exist and the absent fields
// do not.
func assertExportedTags(t *testing.T, path string, want, absent []string) {
	t.Helper()
	out, err := exec.Command("metaflac", "--export-tags-to=-", path).Output()
	if err != nil {
		t.Fatalf("export tags %s: %v", path, err)
	}
	lines := map[string]bool{}
	fields := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		lines[line] = true
		fields[strings.ToUpper(strings.SplitN(line, "=", 2)[0])] = true
	}
	for _, w := range want {
		if !lines[w] {
			t.Errorf("%s: missing %s in\n%s", filepath.Base(path), w, out)
		}
	}
	for _, a := range absent {
		if fields[a] {
			t.Errorf("%s: unexpected %s in\n%s", filepath.Base(path), a, out)
		}
	}
}

func TestE2E_RunJobGroupsSiblingDiscFoldersIntoOneAlbum(t *testing.T) {
	requireE2EExecutable(t, "shntool")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "flac")
	root := t.TempDir()
	cue := "PERFORMER \"Cuearr Test\"\nTITLE \"Box Set\"\nREM TOTALDISCS 2\nFILE \"disc.wav\" WAVE\n  TRACK 01 AUDIO\n    TITLE \"A\"\n    INDEX 01 00:00:00\n  TRACK 02 AUDIO\n    TITLE \"B\"\n    INDEX 01 00:03:00\n"
	for _, d := range []string{"CD1", "CD2"} {
		dir := filepath.Join(root, "Box Set", d)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeSilenceWAV(filepath.Join(dir, "disc.wav"), 6); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "album.cue"), []byte(cue), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	commandRunner := e2eExecRunner{}
	splitter := shntool.New(commandRunner, "shntool")
	if err := splitter.Available(ctx); err != nil {
		e2eUnavailable(t, "shntool not usable: %v", err)
	}
	audio := metaflac.New(commandRunner, "metaflac")
	store := &fakeJobStore{}
	runner := app.JobRunner{
		Store: store, Splitter: splitter, Inspector: audio, Tagger: audio,
		WAVInspector: wavduration.New(nil), Preflight: &fakePreflight{},
	}
	out := t.TempDir()
	run := func(d string) domain.Job {
		dir := filepath.Join(root, "Box Set", d)
		job := domain.Job{ID: "e2e-" + d, Fingerprint: "e2e-" + d, CuePath: filepath.Join(dir, "album.cue"),
			ImagePath: filepath.Join(dir, "disc.wav"), Status: domain.JobQueued, Engine: splitter.Name()}
		if _, err := store.Create(ctx, job); err != nil {
			t.Fatal(err)
		}
		finished, _ := runner.RunJob(ctx, job, out, false)
		return finished
	}
	first := run("CD1")
	if first.Status != domain.JobCompleted {
		t.Fatalf("disc 1 status=%q log=%q", first.Status, first.Log)
	}
	if filepath.Base(first.OutDir) != "Cuearr Test - Box Set" {
		t.Fatalf("out dir=%q", first.OutDir)
	}
	assertExportedTags(t, filepath.Join(first.OutDir, "1-02 - B.flac"),
		[]string{"TRACKNUMBER=2", "TRACKTOTAL=2", "DISCNUMBER=1", "DISCTOTAL=2", "ALBUM=Box Set"}, nil)
	disc1Before, err := os.Stat(filepath.Join(first.OutDir, "1-01 - A.flac"))
	if err != nil {
		t.Fatal(err)
	}
	// Disc 2 targets the same album folder and joins it: disc 1 stays.
	second := run("CD2")
	if second.Status != domain.JobCompleted {
		t.Fatalf("disc 2 status=%q err=%q log=%q", second.Status, second.Error, second.Log)
	}
	if second.OutDir != first.OutDir {
		t.Fatalf("disc 2 out dir=%q want %q", second.OutDir, first.OutDir)
	}
	if !strings.Contains(second.Log, "disc 2 joins the album folder; disc 1 already published there stays") {
		t.Fatalf("log=%q", second.Log)
	}
	entries, err := os.ReadDir(first.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".flac") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "1-01 - A.flac,1-02 - B.flac,2-01 - A.flac,2-02 - B.flac" {
		t.Fatalf("files=%v", names)
	}
	disc1After, err := os.Stat(filepath.Join(first.OutDir, "1-01 - A.flac"))
	if err != nil || !os.SameFile(disc1Before, disc1After) {
		t.Fatalf("disc 1 track was rewritten instead of kept: %v", err)
	}
	assertExportedTags(t, filepath.Join(first.OutDir, "2-02 - B.flac"),
		[]string{"TRACKNUMBER=2", "TRACKTOTAL=2", "DISCNUMBER=2", "DISCTOTAL=2", "ALBUM=Box Set"}, nil)
	assertExportedTags(t, filepath.Join(first.OutDir, "1-02 - B.flac"),
		[]string{"DISCNUMBER=1", "DISCTOTAL=2"}, nil)
}

func TestE2E_RunJobEncodesSingleTrackFiles(t *testing.T) {
	requireE2EExecutable(t, "flac")
	requireE2EExecutable(t, "metaflac")
	album := t.TempDir()
	for _, name := range []string{"disc1.wav", "disc2.wav"} {
		if err := writeSilenceWAV(filepath.Join(album, name), 3); err != nil {
			t.Fatal(err)
		}
	}
	cue := `PERFORMER "Cuearr Test"
TITLE "Single Tracks"
FILE "disc1.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Only One"
    INDEX 01 00:00:00
FILE "disc2.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Only Two"
    INDEX 01 00:00:00
`
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	commandRunner := e2eExecRunner{}
	audio := metaflac.New(commandRunner, "metaflac")
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "e2e-single", Fingerprint: "e2e-single",
		CuePath: filepath.Join(album, "album.cue"), ImagePath: filepath.Join(album, "disc1.wav"),
		Status: domain.JobQueued, Engine: "shntool",
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: shntool.New(commandRunner, "shntool"), Encoder: audio,
		Inspector: audio, Tagger: audio, WAVInspector: wavduration.New(nil),
		Preflight: &fakePreflight{},
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run job: %v (log=%q)", err, finished.Log)
	}
	entries, err := os.ReadDir(finished.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".flac") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "1-01 - Only One.flac,2-01 - Only Two.flac" {
		t.Fatalf("files=%v log=%q", names, finished.Log)
	}
}

func TestE2E_RunJobDecodesWavPackBeforeSplit(t *testing.T) {
	requireE2EExecutable(t, "ffmpeg")
	requireE2EExecutable(t, "wavpack")
	requireE2EExecutable(t, "shntool")
	requireE2EExecutable(t, "metaflac")
	requireE2EExecutable(t, "flac")
	album := t.TempDir()
	wav := filepath.Join(album, "album.wav")
	if err := writeSilenceWAV(wav, 6); err != nil {
		t.Fatal(err)
	}
	encode := exec.Command("wavpack", "-q", wav)
	if out, err := encode.CombinedOutput(); err != nil {
		e2eUnavailable(t, "wavpack encode: %v %s", err, out)
	}
	if err := os.Remove(wav); err != nil {
		t.Fatal(err)
	}
	cue := `PERFORMER "Cuearr Test"
TITLE "WavPack Album"
FILE "album.wv" WAVE
  TRACK 01 AUDIO
    TITLE "Pack A"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Pack B"
    INDEX 01 00:03:00
`
	if err := os.WriteFile(filepath.Join(album, "album.cue"), []byte(cue), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	commandRunner := e2eExecRunner{}
	audio := metaflac.New(commandRunner, "metaflac")
	store := &fakeJobStore{}
	job := domain.Job{
		ID: "e2e-wv", Fingerprint: "e2e-wv",
		CuePath: filepath.Join(album, "album.cue"), ImagePath: filepath.Join(album, "album.wv"),
		Status: domain.JobQueued, Engine: "shntool",
	}
	if _, err := store.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	runner := app.JobRunner{
		Store: store, Splitter: shntool.New(commandRunner, "shntool"),
		Transcoder: ffmpeg.New(commandRunner, "ffmpeg"),
		Inspector:  audio, Tagger: audio, Preflight: &fakePreflight{},
	}
	finished, err := runner.RunJob(ctx, job, t.TempDir(), false)
	if err != nil {
		t.Fatalf("run job: %v (log=%q)", err, finished.Log)
	}
	entries, err := os.ReadDir(finished.OutDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".flac") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "01 - Pack A.flac,02 - Pack B.flac" {
		t.Fatalf("files=%v log=%q", names, finished.Log)
	}
}

func writeSilenceWAV(path string, seconds int) error {
	const (
		rate     = 44100
		channels = 2
		bits     = 16
	)
	dataBytes := rate * seconds * channels * bits / 8
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataBytes))
	write := func(v any) {
		_ = binary.Write(buf, binary.LittleEndian, v)
	}
	buf.WriteString("RIFF")
	write(uint32(36 + dataBytes))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	write(uint32(16))
	write(uint16(1))
	write(uint16(channels))
	write(uint32(rate))
	write(uint32(rate * channels * bits / 8))
	write(uint16(channels * bits / 8))
	write(uint16(bits))
	buf.WriteString("data")
	write(uint32(dataBytes))
	buf.Write(make([]byte, dataBytes))
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
