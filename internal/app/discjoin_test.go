package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

func jobWithOut(id, out string) domain.Job {
	return domain.Job{ID: id, OutDir: out}
}

// publishDisc stages files (name -> content) for jobID and publishes them into
// finalOut as the given discs, like RunJob does for one CUE sheet.
func publishDisc(t *testing.T, base, finalOut, jobID string, discs []int, total int, files map[string]string, extras PublicationExtras) {
	t.Helper()
	staging, err := PrepareStaging(base, jobID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(staging, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	extras.Discs, extras.DiscTotal = discs, total
	if _, err := PublishTracksWith(staging, finalOut, jobID, names, PublishReplaceDir, extras); err != nil {
		t.Fatal(err)
	}
	_ = CleanupStaging(staging)
}

func readManifest(t *testing.T, finalOut string) publicationManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(finalOut, publicationFile))
	if err != nil {
		t.Fatal(err)
	}
	var m publicationManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func flacNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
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
	return strings.Join(names, "|")
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s = %q, %v; want %q", filepath.Base(path), got, err, want)
	}
}

func TestPublish_SiblingDiscsGroupIntoOneAlbumFolder(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box (2020)")
	publishDisc(t, base, final, "job-cd1", []int{1}, 2, map[string]string{
		"1-01 - A.flac": "d1a", "1-02 - B.flac": "d1b",
	}, PublicationExtras{PCMVerified: []ports.PCMDigest{{Source: "cd1.flac", SHA256: "aaa"}}})
	publishDisc(t, base, final, "job-cd2", []int{2}, 2, map[string]string{
		"2-01 - C.flac": "d2c",
	}, PublicationExtras{PCMVerified: []ports.PCMDigest{{Source: "cd2.flac", SHA256: "bbb"}}})

	if got := flacNames(t, final); got != "1-01 - A.flac|1-02 - B.flac|2-01 - C.flac" {
		t.Fatalf("files=%s", got)
	}
	assertContent(t, filepath.Join(final, "1-01 - A.flac"), "d1a")
	assertContent(t, filepath.Join(final, "2-01 - C.flac"), "d2c")
	m := readManifest(t, final)
	if m.JobID != "job-cd2" || m.DiscTotal != 2 || len(m.Discs) != 2 {
		t.Fatalf("manifest=%+v", m)
	}
	if m.Discs[0].Disc != 1 || m.Discs[0].JobID != "job-cd1" || strings.Join(m.Discs[0].Files, "|") != "1-01 - A.flac|1-02 - B.flac" {
		t.Fatalf("disc 1 entry=%+v", m.Discs[0])
	}
	if m.Discs[1].Disc != 2 || m.Discs[1].JobID != "job-cd2" || len(m.Discs[1].PCMVerified) != 1 || m.Discs[1].PCMVerified[0].PCMSHA256 != "bbb" {
		t.Fatalf("disc 2 entry=%+v", m.Discs[1])
	}
	if len(m.Files) != 3 || len(m.PCMVerified) != 2 || m.PCMSHA256 != "" {
		t.Fatalf("files=%v pcm=%v sha=%q", m.Files, m.PCMVerified, m.PCMSHA256)
	}
	// Recovery treats the grouped folder as complete for the last job.
	if complete, err := recoverPublication(jobWithOut("job-cd2", final)); err != nil || !complete {
		t.Fatalf("recover complete=%v err=%v", complete, err)
	}
	// No leftovers next to the album folder.
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".Band") {
			t.Fatalf("leftover %s", e.Name())
		}
	}
}

func TestPublish_ReripReplacesOnlyItsOwnDisc(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	publishDisc(t, base, final, "job-cd1", []int{1}, 0, map[string]string{"1-01 - Old.flac": "old"}, PublicationExtras{})
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - Two.flac": "two"}, PublicationExtras{})
	publishDisc(t, base, final, "job-cd1b", []int{1}, 0, map[string]string{"1-01 - New.flac": "new"}, PublicationExtras{})

	if got := flacNames(t, final); got != "1-01 - New.flac|2-01 - Two.flac" {
		t.Fatalf("files=%s", got)
	}
	m := readManifest(t, final)
	if len(m.Discs) != 2 || m.Discs[0].JobID != "job-cd1b" || m.Discs[1].JobID != "job-cd2" {
		t.Fatalf("discs=%+v", m.Discs)
	}
}

func TestPublish_RetryOfSameJobKeepsOtherDiscs(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	publishDisc(t, base, final, "job-cd1", []int{1}, 0, map[string]string{"1-01 - A.flac": "a"}, PublicationExtras{})
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - B.flac": "b"}, PublicationExtras{})
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - B.flac": "b2"}, PublicationExtras{})
	if got := flacNames(t, final); got != "1-01 - A.flac|2-01 - B.flac" {
		t.Fatalf("files=%s", got)
	}
	assertContent(t, filepath.Join(final, "2-01 - B.flac"), "b2")
}

func TestPublish_JoinsPreGroupingManifest(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	if err := os.MkdirAll(final, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(final, "1-01 - A.flac"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := `{"job_id":"job-old","files":["1-01 - A.flac"],"pcm_sha256":"aaa","pcm_verified":[{"source":"cd1.flac","pcm_sha256":"aaa"}]}`
	if err := os.WriteFile(filepath.Join(final, publicationFile), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - B.flac": "b"}, PublicationExtras{})
	m := readManifest(t, final)
	if len(m.Discs) != 2 || m.Discs[0].JobID != "job-old" || len(m.Discs[0].PCMVerified) != 1 {
		t.Fatalf("discs=%+v", m.Discs)
	}
	if m.PCMSHA256 != "aaa" {
		t.Fatalf("pcm_sha256=%q (only one proof in the folder)", m.PCMSHA256)
	}
}

func TestPublish_DiscAlreadyImportedByLidarrIsNotResurrected(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	publishDisc(t, base, final, "job-cd1", []int{1}, 0, map[string]string{"1-01 - A.flac": "a", "1-02 - B.flac": "b"}, PublicationExtras{})
	// Lidarr moved one track away already.
	if err := os.Remove(filepath.Join(final, "1-01 - A.flac")); err != nil {
		t.Fatal(err)
	}
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - C.flac": "c"}, PublicationExtras{})
	if got := flacNames(t, final); got != "1-02 - B.flac|2-01 - C.flac" {
		t.Fatalf("files=%s", got)
	}
	m := readManifest(t, final)
	if len(m.Discs) != 2 || strings.Join(m.Discs[0].Files, "|") != "1-02 - B.flac" {
		t.Fatalf("discs=%+v", m.Discs)
	}
}

func TestPublish_SheetWithoutDiscsStillReplacesFolder(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Album")
	publishDisc(t, base, final, "job-cd1", []int{1}, 0, map[string]string{"1-01 - A.flac": "a"}, PublicationExtras{})
	publishDisc(t, base, final, "job-plain", nil, 0, map[string]string{"01 - A.flac": "a"}, PublicationExtras{})
	if got := flacNames(t, final); got != "01 - A.flac" {
		t.Fatalf("files=%s", got)
	}
	if m := readManifest(t, final); len(m.Discs) != 0 {
		t.Fatalf("discs=%+v", m.Discs)
	}
}

func TestPublish_JoinCarriesSidecarsAndCopiesWithoutHardLinks(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	publishDisc(t, base, final, "job-cd1", []int{1}, 0, map[string]string{"1-01 - A.flac": "a"}, PublicationExtras{})
	// Pretend disc 1 published a cover.
	if err := os.WriteFile(filepath.Join(final, "cover.jpg"), []byte("jpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := readManifest(t, final)
	m.Sidecars = []string{"cover.jpg"}
	data, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(final, publicationFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	orig := osLink
	t.Cleanup(func() { osLink = orig })
	osLink = func(string, string) error { return errors.New("links not supported") }
	publishDisc(t, base, final, "job-cd2", []int{2}, 0, map[string]string{"2-01 - B.flac": "b"}, PublicationExtras{})
	assertContent(t, filepath.Join(final, "1-01 - A.flac"), "a")
	assertContent(t, filepath.Join(final, "cover.jpg"), "jpg")
	if got := readManifest(t, final).Sidecars; len(got) != 1 || got[0] != "cover.jpg" {
		t.Fatalf("sidecars=%v", got)
	}
}

func TestPublish_MultiDiscSheetRecordsEachDisc(t *testing.T) {
	base := t.TempDir()
	final := filepath.Join(base, "Band - Box")
	publishDisc(t, base, final, "job-all", []int{1, 2}, 2, map[string]string{
		"1-01 - A.flac": "a", "2-01 - B.flac": "b",
	}, PublicationExtras{PCMVerified: []ports.PCMDigest{{Source: "1.flac", SHA256: "x"}, {Source: "2.flac", SHA256: "y"}}})
	m := readManifest(t, final)
	if len(m.Discs) != 2 || m.Discs[0].Files[0] != "1-01 - A.flac" || m.Discs[1].Files[0] != "2-01 - B.flac" {
		t.Fatalf("discs=%+v", m.Discs)
	}
	if len(m.PCMVerified) != 2 || len(m.Discs[0].PCMVerified) != 0 {
		t.Fatalf("pcm top=%v disc=%v", m.PCMVerified, m.Discs[0].PCMVerified)
	}
}
