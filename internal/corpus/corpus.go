// Package corpus runs the declared album corpus (testdata/corpus/manifest.yaml)
// through the real detection, queue and split pipeline and reports a pass rate.
//
// The manifest is validated by the normal test suite. The pipeline run is the
// corpus build tag: go test -tags corpus ./internal/corpus (see docs/corpus-policies.md).
package corpus

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"gopkg.in/yaml.v3"
)

// MinCases is the declared corpus size floor (issue #40).
const MinCases = 50

// MinCompletedPassRate is the pass-rate floor for expect: completed cases.
const MinCompletedPassRate = 0.95

const (
	ExpectCompleted = "completed"
	ExpectRejected  = "rejected"
)

type Manifest struct {
	Version int    `yaml:"version"`
	Cases   []Case `yaml:"cases"`
}

type Audio struct {
	Name     string `yaml:"name"`
	Format   string `yaml:"format"` // wav, wav-ext, flac, wv, garbage
	Seconds  int    `yaml:"seconds"`
	Rate     int    `yaml:"rate"`
	Bits     int    `yaml:"bits"`
	Channels int    `yaml:"channels"`
}

type Folder struct {
	Dir      string            `yaml:"dir"`
	CueName  string            `yaml:"cue_name"`
	Cue      string            `yaml:"cue"`
	Encoding string            `yaml:"encoding"`
	Newline  string            `yaml:"newline"`
	Audio    []Audio           `yaml:"audio"`
	Extra    map[string]string `yaml:"extra_files"`
	// ExtraBase64 are extra files whose content is base64 (binary sidecars
	// such as a real JPEG cover).
	ExtraBase64 map[string]string `yaml:"extra_base64"`
	// Embed stores the sheet inside the first audio file. For a FLAC (#45):
	// "tag" (CUESHEET Vorbis comment), "block" (CUESHEET metadata block via
	// metaflac --import-cuesheet-from) or "both"; "none" writes a plain FLAC
	// without any CUE sheet. For a WavPack (B10-4): "apev2" (APEv2 Cuesheet
	// item via wvtag). With Embed set, no sidecar .cue is written unless
	// KeepSidecar is true.
	Embed string `yaml:"embed"`
	// EmbedCue is the embedded sheet text; empty uses Cue.
	EmbedCue    string `yaml:"embed_cue"`
	KeepSidecar bool   `yaml:"keep_sidecar"`
	// EmbedTags are Vorbis comments written to the embedded-CUE FLAC.
	EmbedTags map[string]string `yaml:"embed_tags"`
}

type Case struct {
	ID       string `yaml:"id"`
	Category string `yaml:"category"`
	Note     string `yaml:"note"`
	Folder   `yaml:",inline"`
	Pregap   string   `yaml:"pregap"`
	Prior    []Folder `yaml:"prior"`
	Expect   string   `yaml:"expect"`
	Tracks   int      `yaml:"tracks"`
	AlbumDir string   `yaml:"album_dir"`
	Files    []string `yaml:"files"`
	// Tags maps an output file name to tag=value pairs read back with metaflac.
	// An empty value asserts that the tag is absent.
	Tags  map[string]map[string]string `yaml:"tags"`
	Error string                       `yaml:"error"`
	// CopySidecars runs the job with copy_sidecar_assets enabled.
	CopySidecars bool `yaml:"copy_sidecars"`
	// Sidecars must be published next to the tracks, byte-identical to the
	// source; Absent must not appear in the output folder.
	Sidecars []string `yaml:"sidecars"`
	Absent   []string `yaml:"absent"`
}

func Load(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("parse %s: %w", path, err)
	}
	for i := range m.Cases {
		applyDefaults(&m.Cases[i].Folder)
		for j := range m.Cases[i].Prior {
			applyDefaults(&m.Cases[i].Prior[j])
		}
	}
	return m, nil
}

func applyDefaults(f *Folder) {
	if f.CueName == "" {
		f.CueName = "album.cue"
	}
	if f.Encoding == "" {
		f.Encoding = "utf-8"
	}
	if f.Newline == "" {
		f.Newline = "lf"
	}
	if f.Audio == nil {
		f.Audio = []Audio{{Name: "album.flac", Format: "flac", Seconds: 6}}
	}
	for i := range f.Audio {
		a := &f.Audio[i]
		if a.Rate == 0 {
			a.Rate = 44100
		}
		if a.Bits == 0 {
			a.Bits = 16
		}
		if a.Channels == 0 {
			a.Channels = 2
		}
		if a.Seconds == 0 {
			a.Seconds = 6
		}
	}
}

// Validate checks the declaration itself, without running any audio tool.
func (m Manifest) Validate() error {
	var errs []error
	if len(m.Cases) < MinCases {
		errs = append(errs, fmt.Errorf("corpus declares %d cases, need at least %d", len(m.Cases), MinCases))
	}
	seen := map[string]bool{}
	for _, c := range m.Cases {
		if c.ID == "" {
			errs = append(errs, errors.New("case without id"))
			continue
		}
		if seen[c.ID] {
			errs = append(errs, fmt.Errorf("%s: duplicate id", c.ID))
		}
		seen[c.ID] = true
		if c.Category == "" {
			errs = append(errs, fmt.Errorf("%s: missing category", c.ID))
		}
		switch c.Expect {
		case ExpectCompleted:
			if c.Tracks <= 0 {
				errs = append(errs, fmt.Errorf("%s: expect completed needs tracks", c.ID))
			}
			if (len(c.Sidecars) > 0 || len(c.Absent) > 0) && !c.CopySidecars {
				errs = append(errs, fmt.Errorf("%s: sidecars/absent need copy_sidecars", c.ID))
			}
			if len(c.Files) > 0 && len(c.Files) != c.Tracks {
				errs = append(errs, fmt.Errorf("%s: %d files declared for %d tracks", c.ID, len(c.Files), c.Tracks))
			}
		case ExpectRejected:
			if c.Tracks != 0 || len(c.Files) != 0 {
				errs = append(errs, fmt.Errorf("%s: rejected case declares output", c.ID))
			}
		default:
			errs = append(errs, fmt.Errorf("%s: expect must be completed or rejected, got %q", c.ID, c.Expect))
		}
		if c.Pregap != "" && c.Pregap != "keep" && c.Pregap != "drop" {
			errs = append(errs, fmt.Errorf("%s: pregap must be keep or drop", c.ID))
		}
		for _, f := range append([]Folder{c.Folder}, c.Prior...) {
			if _, err := EncodeCue(f.Cue, f.Encoding, f.Newline); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", c.ID, err))
			}
			switch f.Embed {
			case "":
			case "tag", "block", "both", "none":
				if len(f.Audio) == 0 || f.Audio[0].Format != "flac" {
					errs = append(errs, fmt.Errorf("%s: embed %q needs a flac first audio file", c.ID, f.Embed))
				}
				if f.Embed == "none" && (f.Cue != "" || f.EmbedCue != "" || f.KeepSidecar) {
					errs = append(errs, fmt.Errorf("%s: embed none must not declare a sheet", c.ID))
				}
			case "apev2":
				if len(f.Audio) == 0 || f.Audio[0].Format != "wv" {
					errs = append(errs, fmt.Errorf("%s: embed apev2 needs a wv first audio file", c.ID))
				}
			default:
				errs = append(errs, fmt.Errorf("%s: embed must be tag, block, both, none or apev2, got %q", c.ID, f.Embed))
			}
			for name, body := range f.ExtraBase64 {
				if _, err := base64.StdEncoding.DecodeString(body); err != nil {
					errs = append(errs, fmt.Errorf("%s: extra_base64 %s: %w", c.ID, name, err))
				}
			}
			for _, a := range f.Audio {
				switch a.Format {
				case "wav", "wav-ext", "flac", "wv", "garbage":
				default:
					errs = append(errs, fmt.Errorf("%s: unknown audio format %q", c.ID, a.Format))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// EncodeCue turns the UTF-8 sheet text of the manifest into the bytes on disk.
func EncodeCue(text, encoding, newline string) ([]byte, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	switch newline {
	case "lf":
	case "crlf":
		text = strings.ReplaceAll(text, "\n", "\r\n")
	case "cr":
		text = strings.ReplaceAll(text, "\n", "\r")
	case "mixed":
		lines := strings.SplitAfter(text, "\n")
		for i := range lines {
			if i%2 == 1 {
				lines[i] = strings.Replace(lines[i], "\n", "\r\n", 1)
			}
		}
		text = strings.Join(lines, "")
	default:
		return nil, fmt.Errorf("unknown newline %q", newline)
	}
	switch encoding {
	case "utf-8":
		return []byte(text), nil
	case "utf-8-bom":
		return append([]byte{0xEF, 0xBB, 0xBF}, text...), nil
	case "utf-16le-bom":
		return append([]byte{0xFF, 0xFE}, utf16Bytes(text, false)...), nil
	case "utf-16be-bom":
		return append([]byte{0xFE, 0xFF}, utf16Bytes(text, true)...), nil
	case "utf-16le-nobom":
		return utf16Bytes(text, false), nil
	case "shift-jis":
		return japanese.ShiftJIS.NewEncoder().Bytes([]byte(text))
	case "windows-1252":
		return charmap.Windows1252.NewEncoder().Bytes([]byte(text))
	case "iso-8859-1":
		return charmap.ISO8859_1.NewEncoder().Bytes([]byte(text))
	default:
		return nil, fmt.Errorf("unknown encoding %q", encoding)
	}
}

func utf16Bytes(text string, bigEndian bool) []byte {
	units := utf16.Encode([]rune(text))
	out := make([]byte, 0, len(units)*2)
	for _, u := range units {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

// WriteFolder materializes one album folder: the sheet, extra files and synthetic audio.
func WriteFolder(dir string, f Folder) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cue, err := EncodeCue(f.Cue, f.Encoding, f.Newline)
	if err != nil {
		return err
	}
	if f.Embed == "" || f.KeepSidecar {
		if err := os.WriteFile(filepath.Join(dir, f.CueName), cue, 0o644); err != nil {
			return err
		}
	}
	for name, body := range f.Extra {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	for name, body := range f.ExtraBase64 {
		data, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return fmt.Errorf("extra_base64 %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	for _, a := range f.Audio {
		if err := writeAudio(dir, a); err != nil {
			return fmt.Errorf("audio %s: %w", a.Name, err)
		}
	}
	if f.Embed != "" && f.Embed != "none" {
		if err := embedCue(dir, f); err != nil {
			return fmt.Errorf("embed %s: %w", f.Embed, err)
		}
	} else if f.Embed == "none" && len(f.EmbedTags) > 0 {
		if err := setFLACTags(filepath.Join(dir, f.Audio[0].Name), f.EmbedTags); err != nil {
			return err
		}
	}
	return nil
}

// embedCue writes the sheet into the first audio file with metaflac (FLAC)
// or wvtag (WavPack APEv2). The
// temporary .cue lives outside dir so the album folder has no sidecar.
func embedCue(dir string, f Folder) error {
	text := f.EmbedCue
	if text == "" {
		text = f.Cue
	}
	tmp, err := os.MkdirTemp("", "cuearr-corpus-embed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	sheet := filepath.Join(tmp, "embedded.cue")
	if err := os.WriteFile(sheet, []byte(text), 0o644); err != nil {
		return err
	}
	target := filepath.Join(dir, f.Audio[0].Name)
	if f.Embed == "apev2" {
		if out, err := exec.Command("wvtag", "-q", "-w", "Cuesheet=@"+sheet, target).CombinedOutput(); err != nil {
			return fmt.Errorf("wvtag: %v: %s", err, out)
		}
		return nil
	}
	var args []string
	if f.Embed == "block" || f.Embed == "both" {
		args = append(args, "--import-cuesheet-from="+sheet)
	}
	if f.Embed == "tag" || f.Embed == "both" {
		args = append(args, "--set-tag-from-file=CUESHEET="+sheet)
	}
	args = append(args, target)
	if out, err := exec.Command("metaflac", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("metaflac: %v: %s", err, out)
	}
	return setFLACTags(target, f.EmbedTags)
}

func setFLACTags(target string, tags map[string]string) error {
	if len(tags) == 0 {
		return nil
	}
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	args := make([]string, 0, len(keys)+1)
	for _, k := range keys {
		args = append(args, "--set-tag="+k+"="+tags[k])
	}
	args = append(args, target)
	if out, err := exec.Command("metaflac", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("metaflac tags: %v: %s", err, out)
	}
	return nil
}

func writeAudio(dir string, a Audio) error {
	target := filepath.Join(dir, a.Name)
	switch a.Format {
	case "garbage":
		return os.WriteFile(target, bytes.Repeat([]byte("not audio "), 4096), 0o644)
	case "wav":
		return os.WriteFile(target, silenceWAV(a, false), 0o644)
	case "wav-ext":
		return os.WriteFile(target, silenceWAV(a, true), 0o644)
	}
	tmp := filepath.Join(dir, ".corpus-source.wav")
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, silenceWAV(a, a.Bits > 16 || a.Channels > 2), 0o644); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch a.Format {
	case "flac":
		cmd = exec.Command("flac", "-s", "-f", "-o", target, tmp)
	case "wv":
		cmd = exec.Command("wavpack", "-q", "-y", tmp, "-o", target)
	default:
		return fmt.Errorf("unknown format %q", a.Format)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

// silenceWAV is a deterministic PCM image. The samples are seeded pseudo-random
// noise rather than zeros so bit-exact PCM verification proves every sample
// lands in the right track (a zero image would hide an offset).
func silenceWAV(a Audio, extensible bool) []byte {
	block := a.Channels * a.Bits / 8
	data := a.Rate * a.Seconds * block
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	fmtSize := 16
	if extensible {
		fmtSize = 40
	}
	b.WriteString("RIFF")
	w(uint32(4 + 8 + fmtSize + 8 + data))
	b.WriteString("WAVEfmt ")
	w(uint32(fmtSize))
	if extensible {
		w(uint16(0xFFFE))
	} else {
		w(uint16(1))
	}
	w(uint16(a.Channels))
	w(uint32(a.Rate))
	w(uint32(a.Rate * block))
	w(uint16(block))
	w(uint16(a.Bits))
	if extensible {
		w(uint16(22))
		w(uint16(a.Bits))
		var mask uint32
		for i := 0; i < a.Channels; i++ {
			mask |= 1 << i
		}
		w(mask)
		// KSDATAFORMAT_SUBTYPE_PCM
		b.Write([]byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x00, 0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71})
	}
	b.WriteString("data")
	w(uint32(data))
	b.Write(noisePCM(data, uint32(a.Rate)^uint32(a.Seconds)<<8^uint32(a.Bits)<<16^uint32(a.Channels)<<24))
	return b.Bytes()
}

// noisePCM returns n deterministic bytes from a 32-bit LCG.
func noisePCM(n int, seed uint32) []byte {
	out := make([]byte, n)
	x := seed | 1
	for i := range out {
		x = x*1664525 + 1013904223
		out[i] = byte(x >> 24)
	}
	return out
}

// Result is one case outcome. Detail is for logs only and is not in the report.
type Result struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Expect   string `json:"expect"`
	Outcome  string `json:"outcome"` // completed or rejected
	Stage    string `json:"stage"`   // detect, run, or "" when completed
	Pass     bool   `json:"pass"`
	Detail   string `json:"-"`
}

// FalseCompleted is a declared rejection that the pipeline completed.
func (r Result) FalseCompleted() bool {
	return r.Expect == ExpectRejected && r.Outcome == ExpectCompleted
}

type Summary struct {
	Total             int     `json:"total"`
	Passed            int     `json:"passed"`
	ExpectCompleted   int     `json:"expect_completed"`
	CompletedPassed   int     `json:"completed_passed"`
	CompletedPassRate float64 `json:"completed_pass_rate"`
	ExpectRejected    int     `json:"expect_rejected"`
	RejectedPassed    int     `json:"rejected_passed"`
	FalseCompleted    int     `json:"false_completed"`
	Gate              string  `json:"gate"`
}

func Summarize(results []Result) Summary {
	var s Summary
	for _, r := range results {
		s.Total++
		if r.Pass {
			s.Passed++
		}
		switch r.Expect {
		case ExpectCompleted:
			s.ExpectCompleted++
			if r.Pass {
				s.CompletedPassed++
			}
		case ExpectRejected:
			s.ExpectRejected++
			if r.Pass {
				s.RejectedPassed++
			}
		}
		if r.FalseCompleted() {
			s.FalseCompleted++
		}
	}
	if s.ExpectCompleted > 0 {
		s.CompletedPassRate = float64(s.CompletedPassed) / float64(s.ExpectCompleted)
	}
	s.Gate = "pass"
	if s.GateError() != nil {
		s.Gate = "fail"
	}
	return s
}

// GateError is the CI rule: no false completed, completed pass rate >= 95%, >= 50 cases.
func (s Summary) GateError() error {
	var errs []error
	if s.Total < MinCases {
		errs = append(errs, fmt.Errorf("only %d cases ran, need %d", s.Total, MinCases))
	}
	if s.FalseCompleted > 0 {
		errs = append(errs, fmt.Errorf("%d false completed", s.FalseCompleted))
	}
	if s.CompletedPassRate < MinCompletedPassRate {
		errs = append(errs, fmt.Errorf("completed pass rate %.1f%% < %.0f%%", 100*s.CompletedPassRate, 100*MinCompletedPassRate))
	}
	return errors.Join(errs...)
}

// Markdown renders a deterministic report: no timings, paths or tool output.
func Markdown(results []Result) string {
	s := Summarize(results)
	sorted := append([]Result(nil), results...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Category != sorted[j].Category {
			return sorted[i].Category < sorted[j].Category
		}
		return sorted[i].ID < sorted[j].ID
	})
	var b strings.Builder
	b.WriteString("# Corpus report\n\n")
	b.WriteString("Generated by \"go test -tags corpus ./internal/corpus\" from testdata/corpus/manifest.yaml. Do not edit by hand; see docs/corpus-policies.md.\n\n")
	fmt.Fprintf(&b, "| Metric | Value |\n|---|---|\n")
	fmt.Fprintf(&b, "| Declared cases | %d |\n", s.Total)
	fmt.Fprintf(&b, "| Passed | %d / %d |\n", s.Passed, s.Total)
	fmt.Fprintf(&b, "| expect: completed pass rate | %d / %d (%.1f%%, gate >= %.0f%%) |\n", s.CompletedPassed, s.ExpectCompleted, 100*s.CompletedPassRate, 100*MinCompletedPassRate)
	fmt.Fprintf(&b, "| expect: rejected matched | %d / %d |\n", s.RejectedPassed, s.ExpectRejected)
	fmt.Fprintf(&b, "| False completed | %d (gate = 0) |\n", s.FalseCompleted)
	fmt.Fprintf(&b, "| Gate | **%s** |\n\n", s.Gate)
	cats := map[string][2]int{}
	var names []string
	for _, r := range sorted {
		c, ok := cats[r.Category]
		if !ok {
			names = append(names, r.Category)
		}
		c[1]++
		if r.Pass {
			c[0]++
		}
		cats[r.Category] = c
	}
	b.WriteString("| Category | Passed |\n|---|---|\n")
	for _, n := range names {
		fmt.Fprintf(&b, "| %s | %d / %d |\n", n, cats[n][0], cats[n][1])
	}
	b.WriteString("\n| Case | Category | Expect | Outcome | Stage | Result |\n|---|---|---|---|---|---|\n")
	for _, r := range sorted {
		res := "pass"
		if !r.Pass {
			res = "**FAIL**"
			if r.FalseCompleted() {
				res = "**FALSE COMPLETED**"
			}
		}
		stage := r.Stage
		if stage == "" {
			stage = "-"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", r.ID, r.Category, r.Expect, r.Outcome, stage, res)
	}
	return b.String()
}

func JSON(results []Result) ([]byte, error) {
	return json.MarshalIndent(struct {
		Summary Summary  `json:"summary"`
		Cases   []Result `json:"cases"`
	}{Summarize(results), results}, "", "  ")
}
