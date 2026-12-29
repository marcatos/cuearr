package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
)

// Exit codes of "cuearr check", matching docs/compatibility.md.
const (
	checkExitOK       = 0 // the folder would be split
	checkExitRejected = 1 // not an album, rejected sheet or unreadable audio
	checkExitUsage    = 2 // bad flags or arguments
)

// CheckReport is what "cuearr check" prints. It is computed without writing
// anything: no staging folder, no SQLite, no output folder, no temp files.
type CheckReport struct {
	Path      string `json:"path"`
	Verdict   string `json:"verdict"` // "would_split" or "rejected"
	Error     string `json:"error,omitempty"`
	Source    string `json:"source,omitempty"` // sidecar, embedded-tag, embedded-block, embedded-apev2
	CuePath   string `json:"cue_path,omitempty"`
	Encoding  string `json:"encoding,omitempty"`
	Artist    string `json:"artist,omitempty"`
	Album     string `json:"album,omitempty"`
	Date      string `json:"date,omitempty"`
	Genre     string `json:"genre,omitempty"`
	Discs     []int  `json:"discs,omitempty"`
	DiscTotal int    `json:"disc_total,omitempty"`
	Pregap    string `json:"pregap"`
	AlbumDir  string `json:"album_dir,omitempty"`
	OutputDir string `json:"output_dir,omitempty"`
	// JoinsDiscs lists the discs already published in OutputDir that stay
	// next to this disc (sibling CD1/, CD2/ folders grouped into one album).
	JoinsDiscs []int        `json:"joins_discs,omitempty"`
	Images     []CheckImage `json:"images,omitempty"`
	Tracks     []CheckTrack `json:"tracks,omitempty"`
	Warnings   []string     `json:"warnings,omitempty"`
	// Sidecars previews the allowlisted artwork and rip logs that would be
	// published with the tracks when copy_sidecar_assets is on.
	Sidecars        []string           `json:"sidecars,omitempty"`
	SidecarsSkipped []CheckSidecarSkip `json:"sidecars_skipped,omitempty"`
	Duration        time.Duration      `json:"-"`
}

// CheckSidecarSkip is a sidecar candidate the publish step would skip.
type CheckSidecarSkip struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type CheckImage struct {
	Name       string  `json:"name"`
	Format     string  `json:"format"`
	Bytes      int64   `json:"bytes"`
	SampleRate int     `json:"sample_rate,omitempty"`
	Bits       int     `json:"bits,omitempty"`
	Channels   int     `json:"channels,omitempty"`
	Seconds    float64 `json:"seconds,omitempty"`
}

type CheckTrack struct {
	Number    int               `json:"number"`
	Disc      int               `json:"disc,omitempty"`
	Tags      map[string]string `json:"tags,omitempty"`
	Title     string            `json:"title,omitempty"`
	Performer string            `json:"performer,omitempty"`
	Start     string            `json:"start"`
	Seconds   float64           `json:"seconds,omitempty"`
	File      string            `json:"file"`
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	pregap := fs.String("pregap", domain.PregapDrop, "pregap mode to preview: drop or keep")
	out := fs.String("out", "", "output root to preview the published folder and check disc collisions (read only)")
	preferFLAC := fs.Bool("prefer-flac-cue", false, "prefer matching FLAC CUE over WAV alternatives")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: cuearr check [--json] [--pregap drop|keep] [--out DIR] [--prefer-flac-cue] <album-folder|album.cue|album.flac|album.wv>")
		fs.PrintDefaults()
	}
	// Accept flags after the path too: "cuearr check /watch/x --json".
	var positional []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return checkExitOK
			}
			return checkExitUsage
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if len(positional) != 1 {
		fs.Usage()
		return checkExitUsage
	}
	if *pregap != domain.PregapDrop && *pregap != domain.PregapKeep {
		fmt.Fprintf(stderr, "check: --pregap must be drop or keep, got %q\n", *pregap)
		return checkExitUsage
	}
	// Detection logs at info level; check prints its own report instead.
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	report := checkAlbumWithOptions(context.Background(), positional[0], *pregap, *out, *preferFLAC)
	slog.SetDefault(prev)
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	} else {
		writeCheckText(stdout, report)
	}
	if report.Verdict != "would_split" {
		return checkExitRejected
	}
	return checkExitOK
}

// CheckAlbum inspects one album folder the way the scanner and worker would,
// strictly read-only.
func CheckAlbum(ctx context.Context, target, pregap, outRoot string) CheckReport {
	return checkAlbumWithOptions(ctx, target, pregap, outRoot, false)
}

func checkAlbumWithOptions(ctx context.Context, target, pregap, outRoot string, preferFLAC bool) CheckReport {
	start := time.Now()
	report := CheckReport{Path: target, Verdict: "rejected", Pregap: pregap}
	defer func() { report.Duration = time.Since(start) }()
	reject := func(err error) CheckReport {
		report.Error = err.Error()
		return report
	}
	dir, err := checkDir(target)
	if err != nil {
		return reject(err)
	}
	report.Path = dir
	// The fingerprint hash reads the whole image; check does not need it.
	noHash := func(string) (string, error) { return "", nil }
	plan, err := app.DetectAlbumWithPreference(ctx, dir, os.ReadFile, listDirEntries, nil, noHash, preferFLAC)
	if err != nil {
		if errors.Is(err, domain.ErrImageNotFound) {
			return reject(fmt.Errorf("not an album Cuearr would queue: %w", err))
		}
		return reject(err)
	}
	report.CuePath = plan.CuePath
	var cueBytes []byte
	if domain.IsEmbeddedCuePath(plan.CuePath) {
		embedded, err := domain.ReadEmbeddedCueFile(plan.CuePath)
		if err != nil {
			return reject(err)
		}
		report.Source = "embedded-block"
		report.Encoding = "flac-cuesheet-block"
		if len(embedded.TagText) > 0 {
			report.Source = "embedded-tag"
			_, report.Encoding = domain.DecodeCueBytes(embedded.TagText)
		}
		if strings.EqualFold(filepath.Ext(plan.CuePath), ".wv") {
			report.Source = "embedded-apev2"
		}
		if cueBytes, err = domain.EmbeddedCueSheet(filepath.Base(plan.CuePath), embedded); err != nil {
			return reject(err)
		}
	} else {
		report.Source = "sidecar"
		if cueBytes, err = os.ReadFile(plan.CuePath); err != nil {
			return reject(err)
		}
		_, report.Encoding = domain.DecodeCueBytes(cueBytes)
		if report.Encoding == "windows-1252" || report.Encoding == "shift-jis" {
			report.Warnings = append(report.Warnings, "sheet is not Unicode; decoded as "+report.Encoding+", check accents in the titles below")
		}
	}
	sheet, err := domain.ParseCue(cueBytes)
	if err != nil {
		return reject(err)
	}
	sheet = sheet.WithDiscHint(plan.CuePath)
	report.DiscTotal = sheet.DiscTotal
	report.Artist, report.Album, report.Date, report.Genre = sheet.Performer, sheet.Title, sheet.Date, sheet.Genre
	if name, ok := domain.AlbumDir(sheet); ok {
		report.AlbumDir = name
	} else {
		report.Warnings = append(report.Warnings, "sheet has no album PERFORMER/TITLE; output uses a collision-safe fallback folder name")
	}
	discs := map[int]bool{}
	for _, tr := range sheet.Tracks {
		if tr.Disc > 0 {
			discs[tr.Disc] = true
		}
	}
	for d := range discs {
		report.Discs = append(report.Discs, d)
	}
	sort.Ints(report.Discs)

	durations := map[string]time.Duration{}
	for _, imagePath := range plan.ImagePaths {
		img, dur, err := inspectImage(imagePath)
		if err != nil {
			return reject(fmt.Errorf("audio %s: %w", filepath.Base(imagePath), err))
		}
		report.Images = append(report.Images, img)
		if dur > 0 {
			durations[filepath.Base(imagePath)] = dur
		}
	}

	if len(sheet.Tracks) > 0 {
		if first := strings.TrimSpace(sheet.Tracks[0].Index01); first != "" && first != "00:00:00" {
			if pregap == domain.PregapKeep {
				report.Warnings = append(report.Warnings, "track 1 starts at "+first+"; the pregap is kept as track 0 (--pregap keep)")
			} else {
				report.Warnings = append(report.Warnings, "track 1 starts at "+first+"; the pregap audio before it is dropped (pregap: drop)")
			}
		}
	}
	split := sheet.WithPregap(pregap)
	groups := split.FileGroups()
	if len(groups) == 0 {
		groups = []domain.CueSheet{split}
	}
	for i, group := range groups {
		name := group.File
		if name == "" && i < len(plan.ImagePaths) {
			name = filepath.Base(plan.ImagePaths[i])
		}
		if domain.IsEmbeddedCuePath(plan.CuePath) {
			name = filepath.Base(plan.CuePath)
		}
		total, known := durations[name]
		var lengths []time.Duration
		if known {
			lengths, err = domain.ExpectedTrackDurations(group, total)
			if err != nil {
				return reject(fmt.Errorf("%s: %w", name, err))
			}
		} else if _, err := domain.ExpectedTrackDurations(group, 1<<62); err != nil {
			return reject(fmt.Errorf("%s: %w", name, err))
		}
		for j, tr := range group.Tracks {
			ct := CheckTrack{Number: tr.Number, Disc: tr.Disc, Title: tr.Title, Performer: tr.Performer, Start: tr.Index01, File: domain.TrackFileName(tr), Tags: numberTags(sheet, tr)}
			if lengths != nil {
				ct.Seconds = roundSeconds(lengths[j])
				if lengths[j] <= 0 {
					return reject(fmt.Errorf("track %d has no audio (INDEX 01 at the end of %s)", tr.Number, name))
				}
			}
			report.Tracks = append(report.Tracks, ct)
		}
	}
	if len(report.Tracks) < 2 && report.Source != "sidecar" {
		return reject(errors.New("embedded sheet with fewer than two tracks is not split"))
	}
	if len(report.Tracks) == 1 {
		report.Warnings = append(report.Warnings, "single-track sheet: the image is re-encoded as one FLAC")
	}

	if outRoot != "" && report.AlbumDir != "" {
		report.OutputDir = filepath.Join(outRoot, report.AlbumDir)
		kept, err := app.PreviewDiscJoin(report.OutputDir, sheet)
		if err != nil {
			return reject(err)
		}
		report.JoinsDiscs = kept
		if _, err := os.Stat(report.OutputDir); err == nil && len(kept) == 0 {
			report.Warnings = append(report.Warnings, "output folder already exists; publishing replaces the tracks it owns")
		}
	}
	reserved := make([]string, 0, len(report.Tracks))
	for _, t := range report.Tracks {
		reserved = append(reserved, t.File)
	}
	if side, err := app.PreviewSidecars(filepath.Dir(plan.CuePath), reserved); err != nil {
		report.Warnings = append(report.Warnings, "sidecar preview: "+err.Error())
	} else {
		report.Sidecars = side.Copied
		for _, sk := range side.Skipped {
			report.SidecarsSkipped = append(report.SidecarsSkipped, CheckSidecarSkip{Name: sk.Name, Reason: sk.Reason})
		}
	}
	report.Verdict = "would_split"
	return report
}

func checkDir(target string) (string, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return abs, nil
	}
	return filepath.Dir(abs), nil
}

// inspectImage reads the header of an image file: FLAC STREAMINFO or the WAV
// fmt/data chunks give the duration; WavPack, APE and TTA are checked by
// their magic only (the worker decodes them with ffmpeg).
func inspectImage(path string) (CheckImage, time.Duration, error) {
	img := CheckImage{Name: filepath.Base(path)}
	f, err := os.Open(path)
	if err != nil {
		return img, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return img, 0, err
	}
	img.Bytes = info.Size()
	head := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	ext := strings.ToLower(filepath.Ext(path))
	var dur time.Duration
	switch {
	case bytes.HasPrefix(head, []byte("fLaC")):
		img.Format = "flac"
		if len(head) < 42 || head[4]&0x7f != 0 {
			return img, 0, errors.New("FLAC without STREAMINFO")
		}
		si := head[8:42]
		img.SampleRate = int(si[10])<<12 | int(si[11])<<4 | int(si[12])>>4
		img.Channels = int(si[12]>>1&0x07) + 1
		img.Bits = int(si[12]&0x01)<<4 | int(si[13])>>4 + 1
		total := uint64(si[13]&0x0f)<<32 | uint64(binary.BigEndian.Uint32(si[14:18]))
		if img.SampleRate == 0 {
			return img, 0, errors.New("FLAC STREAMINFO has sample rate 0")
		}
		if total > 0 {
			dur = time.Duration(total) * time.Second / time.Duration(img.SampleRate)
		}
	case len(head) >= 12 && string(head[0:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		img.Format = "wav"
		d, err := wavHeader(head, &img)
		if err != nil {
			return img, 0, err
		}
		dur = d
	case bytes.HasPrefix(head, []byte("wvpk")):
		img.Format = "wavpack"
	case bytes.HasPrefix(head, []byte("MAC ")):
		img.Format = "ape"
	case bytes.HasPrefix(head, []byte("TTA1")):
		img.Format = "tta"
	default:
		return img, 0, fmt.Errorf("not a %s audio file (unknown header)", strings.TrimPrefix(ext, "."))
	}
	if dur > 0 {
		img.Seconds = roundSeconds(dur)
	}
	return img, dur, nil
}

func wavHeader(head []byte, img *CheckImage) (time.Duration, error) {
	pos := 12
	blockAlign := 0
	for pos+8 <= len(head) {
		id := string(head[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(head[pos+4 : pos+8]))
		body := pos + 8
		switch id {
		case "fmt ":
			if body+16 > len(head) {
				return 0, errors.New("WAV fmt chunk is truncated")
			}
			img.Channels = int(binary.LittleEndian.Uint16(head[body+2:]))
			img.SampleRate = int(binary.LittleEndian.Uint32(head[body+4:]))
			blockAlign = int(binary.LittleEndian.Uint16(head[body+12:]))
			img.Bits = int(binary.LittleEndian.Uint16(head[body+14:]))
		case "data":
			if blockAlign == 0 || img.SampleRate == 0 {
				return 0, errors.New("WAV data chunk before a valid fmt chunk")
			}
			frames := size / blockAlign
			return time.Duration(frames) * time.Second / time.Duration(img.SampleRate), nil
		}
		pos = body + size + size%2
	}
	return 0, errors.New("WAV without a data chunk in its first 64 KiB")
}

func roundSeconds(d time.Duration) float64 {
	return float64(d.Round(10*time.Millisecond)) / float64(time.Second)
}

func writeCheckText(w io.Writer, r CheckReport) {
	fmt.Fprintf(w, "Folder:   %s\n", r.Path)
	if r.Source != "" {
		fmt.Fprintf(w, "CUE:      %s (%s, %s)\n", r.CuePath, r.Source, r.Encoding)
	}
	if r.Album != "" || r.Artist != "" {
		fmt.Fprintf(w, "Album:    %s — %s", r.Artist, r.Album)
		if r.Date != "" {
			fmt.Fprintf(w, " (%s)", r.Date)
		}
		fmt.Fprintln(w)
	}
	if len(r.Discs) > 0 {
		fmt.Fprintf(w, "Discs:    %v", r.Discs)
		if r.DiscTotal > 0 {
			fmt.Fprintf(w, " of %d", r.DiscTotal)
		}
		fmt.Fprintln(w, " (DISCNUMBER/DISCTOTAL tags)")
	}
	for _, img := range r.Images {
		fmt.Fprintf(w, "Image:    %s %s", img.Name, img.Format)
		if img.SampleRate > 0 {
			fmt.Fprintf(w, " %d Hz %d-bit %d ch", img.SampleRate, img.Bits, img.Channels)
		}
		if img.Seconds > 0 {
			fmt.Fprintf(w, " %.2fs", img.Seconds)
		}
		fmt.Fprintln(w)
	}
	if r.AlbumDir != "" {
		fmt.Fprintf(w, "Output:   %s\n", firstNonEmpty(r.OutputDir, r.AlbumDir))
	}
	if len(r.JoinsDiscs) > 0 {
		fmt.Fprintf(w, "Joins:    disc %v already published there stays; this sheet replaces only disc %v\n", r.JoinsDiscs, r.Discs)
	}
	if len(r.Tracks) > 0 {
		fmt.Fprintf(w, "Tracks:   %d (pregap: %s)\n", len(r.Tracks), r.Pregap)
		for _, t := range r.Tracks {
			fmt.Fprintf(w, "  %-8s %s", t.Start, t.File)
			if t.Seconds > 0 {
				fmt.Fprintf(w, "  [%.2fs]", t.Seconds)
			}
			fmt.Fprintln(w)
		}
	}
	if len(r.Sidecars) > 0 {
		fmt.Fprintf(w, "Sidecars: %s (published only with copy_sidecar_assets on)\n", strings.Join(r.Sidecars, ", "))
	}
	for _, sk := range r.SidecarsSkipped {
		fmt.Fprintf(w, "Sidecar:  %s skipped (%s)\n", sk.Name, sk.Reason)
	}
	for _, warn := range r.Warnings {
		fmt.Fprintf(w, "Warning:  %s\n", warn)
	}
	if r.Verdict == "would_split" {
		fmt.Fprintln(w, "Result:   OK, Cuearr would split this album (nothing was written)")
		return
	}
	fmt.Fprintf(w, "Result:   REJECTED: %s\n", r.Error)
}

// numberTags is the TRACKNUMBER/TRACKTOTAL/DISCNUMBER/DISCTOTAL set the
// tagger writes for tr, derived by the same domain code.
func numberTags(sheet domain.CueSheet, tr domain.CueTrack) map[string]string {
	d := sheet.TagsForTrack(tr)
	tags := map[string]string{"TRACKNUMBER": strconv.Itoa(tr.Number)}
	for k, v := range map[string]string{"TRACKTOTAL": d.TrackTotal, "DISCNUMBER": d.DiscNumber, "DISCTOTAL": d.DiscTotal} {
		if v != "" {
			tags[k] = v
		}
	}
	return tags
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
