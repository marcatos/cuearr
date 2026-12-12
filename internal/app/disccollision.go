package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/marcatos/cuearr/internal/domain"
)

// ErrDiscCollision stops a disc of a multi-disc album from replacing a
// different disc that another job already published into the same
// "Artist - Album (Year)" folder. This happens when discs sit in sibling
// folders (CD1/, CD2/) each with its own CUE sheet.
var ErrDiscCollision = errors.New("album folder already holds another disc of this album")

var discTrackName = regexp.MustCompile(`^(\d+)-\d{2,}( - .*)?\.flac$`)

// checkDiscCollision returns ErrDiscCollision when finalOut was published by
// another job, still holds disc-numbered tracks, and none of those discs are
// the discs this sheet would publish. A retry of the same job, a re-rip of
// the same disc, and a folder Lidarr already emptied are all allowed.
func checkDiscCollision(finalOut, jobID string, sheet domain.CueSheet) error {
	incoming := sheetDiscs(sheet)
	if len(incoming) == 0 {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(finalOut, publicationFile))
	if err != nil {
		return nil
	}
	var manifest publicationManifest
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.JobID == "" || manifest.JobID == jobID {
		return nil
	}
	existing := map[int]bool{}
	for _, name := range manifest.Files {
		base := filepath.Base(name)
		m := discTrackName.FindStringSubmatch(base)
		if m == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(finalOut, base)); err != nil {
			continue
		}
		disc, _ := strconv.Atoi(m[1])
		existing[disc] = true
	}
	if len(existing) == 0 {
		return nil
	}
	for disc := range incoming {
		if existing[disc] {
			return nil
		}
	}
	return fmt.Errorf("%w: %q holds disc %s from job %s, this job publishes disc %s; put every disc in one folder with one CUE sheet (REM DISCNUMBER per FILE), or let Lidarr import the first disc before the next one is split",
		ErrDiscCollision, finalOut, discList(existing), manifest.JobID, discList(incoming))
}

// CheckDiscCollision is the read-only form of the publish-time disc check,
// for "cuearr check --out": it reports whether publishing sheet into finalOut
// would be refused because another job published a different disc there.
func CheckDiscCollision(finalOut string, sheet domain.CueSheet) error {
	return checkDiscCollision(finalOut, "", sheet)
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

func discList(discs map[int]bool) string {
	nums := make([]int, 0, len(discs))
	for d := range discs {
		nums = append(nums, d)
	}
	sort.Ints(nums)
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}
