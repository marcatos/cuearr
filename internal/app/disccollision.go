package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marcatos/cuearr/internal/domain"
)

// ErrDiscCollision stops a disc of a multi-disc album from joining an album
// folder whose published discs belong to a different box set: the published
// discs and the incoming sheet disagree on the number of discs, or the
// incoming disc is beyond the published disc total.
//
// Discs in sibling folders (CD1/, CD2/) that agree are grouped instead: each
// disc publishes into the same "Artist - Album (Year)" folder and replaces only
// its own tracks (see joinPublishedDiscs).
var ErrDiscCollision = errors.New("album folder already holds another disc of this album")

var discTrackName = regexp.MustCompile(`^(\d+)-\d{2,}( - .*)?\.flac$`)

// publicationDisc records one disc of a grouped multi-disc album folder in the
// publication manifest: which job published it and which files are its own.
type publicationDisc struct {
	Disc        int              `json:"disc"`
	JobID       string           `json:"job_id"`
	Files       []string         `json:"files"`
	PCMVerified []publicationPCM `json:"pcm_verified,omitempty"`
}

// checkDiscCollision returns ErrDiscCollision when finalOut holds discs that
// another publication left there and this sheet cannot join them: both know
// the disc total and it differs, or this sheet publishes a disc beyond the
// published total. A retry, a re-rip of the same disc, a new disc of the same
// box set and a folder Lidarr already emptied are all allowed.
func checkDiscCollision(finalOut, jobID string, sheet domain.CueSheet) error {
	_, err := planDiscJoin(finalOut, sheet)
	return err
}

// CheckDiscCollision is the read-only form of the publish-time disc check,
// for "cuearr check --out": it reports whether publishing sheet into finalOut
// would be refused because the discs already there belong to another box set.
func CheckDiscCollision(finalOut string, sheet domain.CueSheet) error {
	return checkDiscCollision(finalOut, "", sheet)
}

// PreviewDiscJoin is the read-only form of disc grouping for "cuearr check
// --out": it returns the disc numbers already published in finalOut that
// publishing sheet would keep next to its own tracks, or ErrDiscCollision.
func PreviewDiscJoin(finalOut string, sheet domain.CueSheet) ([]int, error) {
	kept, err := planDiscJoin(finalOut, sheet)
	if err != nil {
		return nil, err
	}
	nums := make([]int, 0, len(kept))
	for _, d := range kept {
		nums = append(nums, d.Disc)
	}
	return nums, nil
}

// planDiscJoin returns the published discs of finalOut that a publication of
// sheet keeps: every disc the sheet does not publish itself whose tracks are
// still in the folder. A sheet without disc numbers keeps nothing (it replaces
// the folder, as before grouping existed).
func planDiscJoin(finalOut string, sheet domain.CueSheet) ([]publicationDisc, error) {
	incoming := sheetDiscs(sheet)
	if len(incoming) == 0 {
		return nil, nil
	}
	manifest, ok := readPublication(finalOut)
	if !ok {
		return nil, nil
	}
	kept := keptDiscs(finalOut, manifest, incoming)
	if len(kept) == 0 {
		return nil, nil
	}
	existing := map[int]bool{}
	for _, d := range kept {
		existing[d.Disc] = true
	}
	if manifest.DiscTotal > 0 && sheet.DiscTotal > 0 && manifest.DiscTotal != sheet.DiscTotal {
		return nil, fmt.Errorf("%w: %q holds disc %s of a %d-disc album, this sheet publishes disc %s of %d discs; check REM TOTALDISCS / the \"of N\" folder marker, or put every disc in one folder with one CUE sheet",
			ErrDiscCollision, finalOut, discList(existing), manifest.DiscTotal, discList(incoming), sheet.DiscTotal)
	}
	if manifest.DiscTotal > 0 {
		for _, disc := range sortedDiscs(incoming) {
			if disc > manifest.DiscTotal {
				return nil, fmt.Errorf("%w: %q holds disc %s of a %d-disc album, this sheet publishes disc %d",
					ErrDiscCollision, finalOut, discList(existing), manifest.DiscTotal, disc)
			}
		}
	}
	if sheet.DiscTotal > 0 {
		for _, disc := range sortedDiscs(existing) {
			if disc > sheet.DiscTotal {
				return nil, fmt.Errorf("%w: %q holds disc %d, this sheet says the album has %d discs",
					ErrDiscCollision, finalOut, disc, sheet.DiscTotal)
			}
		}
	}
	return kept, nil
}

func readPublication(finalOut string) (publicationManifest, bool) {
	data, err := os.ReadFile(filepath.Join(finalOut, publicationFile))
	if err != nil {
		return publicationManifest{}, false
	}
	var manifest publicationManifest
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.JobID == "" {
		return publicationManifest{}, false
	}
	return manifest, true
}

// manifestDiscs returns the discs a manifest records. Manifests written before
// grouping have no "discs" list; their disc-numbered file names ("2-01 - x.flac")
// stand in, all attributed to the manifest's job.
func manifestDiscs(m publicationManifest) []publicationDisc {
	if len(m.Discs) > 0 {
		return m.Discs
	}
	byDisc := map[int]*publicationDisc{}
	for _, name := range m.Files {
		base := filepath.Base(name)
		match := discTrackName.FindStringSubmatch(base)
		if match == nil {
			continue
		}
		disc, _ := strconv.Atoi(match[1])
		if disc < 1 {
			continue
		}
		if byDisc[disc] == nil {
			byDisc[disc] = &publicationDisc{Disc: disc, JobID: m.JobID}
		}
		byDisc[disc].Files = append(byDisc[disc].Files, base)
	}
	out := make([]publicationDisc, 0, len(byDisc))
	for _, d := range byDisc {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Disc < out[j].Disc })
	if len(out) == 1 {
		out[0].PCMVerified = m.PCMVerified
	}
	return out
}

// keptDiscs lists the manifest's discs that incoming does not replace, with
// only the files that are still regular files in finalOut (Lidarr may have
// imported some or all of them already). Discs with no file left are dropped.
func keptDiscs(finalOut string, m publicationManifest, incoming map[int]bool) []publicationDisc {
	var kept []publicationDisc
	for _, d := range manifestDiscs(m) {
		if incoming[d.Disc] || d.Disc < 1 {
			continue
		}
		var files []string
		for _, name := range d.Files {
			if filepath.Base(name) != name || name == publicationFile {
				continue
			}
			info, err := os.Lstat(filepath.Join(finalOut, name))
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			files = append(files, name)
		}
		if len(files) == 0 {
			continue
		}
		d.Files = files
		kept = append(kept, d)
	}
	return kept
}

// joinedPublication is what joinPublishedDiscs carried into the publish dir.
type joinedPublication struct {
	Discs     []publicationDisc
	Sidecars  []string
	DiscTotal int
}

// joinPublishedDiscs hard-links (or copies, where links are not supported) the
// tracks of the discs that stay in finalOut into publishDir, so the atomic
// directory swap publishes the whole box set: the incoming disc replaces only
// its own tracks. Sidecars of the previous publication that the new one does
// not bring are carried too. Nothing in finalOut is modified.
func joinPublishedDiscs(finalOut, publishDir string, incoming map[int]bool) (joinedPublication, error) {
	manifest, ok := readPublication(finalOut)
	if !ok {
		return joinedPublication{}, nil
	}
	out := joinedPublication{DiscTotal: manifest.DiscTotal}
	kept := keptDiscs(finalOut, manifest, incoming)
	if len(kept) == 0 {
		return out, nil
	}
	for _, d := range kept {
		var files []string
		for _, name := range d.Files {
			dst := filepath.Join(publishDir, name)
			if _, err := os.Lstat(dst); err == nil {
				continue // the incoming disc owns this name
			}
			if err := linkOrCopy(filepath.Join(finalOut, name), dst); err != nil {
				return joinedPublication{}, fmt.Errorf("keep disc %d track %q: %w", d.Disc, name, err)
			}
			files = append(files, name)
		}
		if len(files) == 0 {
			continue
		}
		d.Files = files
		out.Discs = append(out.Discs, d)
	}
	for _, name := range manifest.Sidecars {
		if !sidecarPath(name) || name == publicationFile {
			continue
		}
		src := filepath.Join(finalOut, name)
		dst := filepath.Join(publishDir, name)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		if filepath.Base(name) != name {
			// A published manifest is not trusted to read outside finalOut.
			root, err := os.OpenRoot(finalOut)
			if err != nil {
				return joinedPublication{}, err
			}
			info, err := root.Lstat(name)
			limit, signature, badSignature := sidecarRule(name)
			if err != nil || !info.Mode().IsRegular() || limit == 0 || info.Size() > limit {
				root.Close()
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				root.Close()
				return joinedPublication{}, err
			}
			reason := copySidecar(root, name, dst, info, limit, signature, badSignature)
			root.Close()
			if reason != "" {
				return joinedPublication{}, fmt.Errorf("keep sidecar %q: %s", name, reason)
			}
		} else {
			info, err := os.Lstat(src)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if err := linkOrCopy(src, dst); err != nil {
				return joinedPublication{}, fmt.Errorf("keep sidecar %q: %w", name, err)
			}
		}
		out.Sidecars = append(out.Sidecars, name)
	}
	return out, nil
}

var osLink = os.Link

// linkOrCopy makes dst a hard link to src, or a full copy when the filesystem
// refuses hard links. dst must not exist.
func linkOrCopy(src, dst string) error {
	if err := osLink(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// discFiles groups the published file names of one job by disc prefix.
func discFiles(files []string, discs []int) map[int][]string {
	out := map[int][]string{}
	single := len(discs) == 1
	for _, name := range files {
		base := filepath.Base(name)
		if single {
			out[discs[0]] = append(out[discs[0]], base)
			continue
		}
		if m := discTrackName.FindStringSubmatch(base); m != nil {
			disc, _ := strconv.Atoi(m[1])
			out[disc] = append(out[disc], base)
		}
	}
	return out
}

// discJoinLog is the job-log line for a disc that joins an album folder.
func discJoinLog(discs, kept []int) string {
	return fmt.Sprintf("multi-disc: disc %s joins the album folder; disc %s already published there stays", intList(discs), intList(kept))
}

func intList(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

func sheetDiscs(sheet domain.CueSheet) map[int]bool {
	discs := map[int]bool{}
	for _, track := range sheet.Tracks {
		if track.Disc > 0 {
			discs[track.Disc] = true
		}
	}
	return discs
}

func sortedDiscs(discs map[int]bool) []int {
	nums := make([]int, 0, len(discs))
	for d := range discs {
		nums = append(nums, d)
	}
	sort.Ints(nums)
	return nums
}

func discList(discs map[int]bool) string {
	nums := sortedDiscs(discs)
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}
