package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type DirEntry struct {
	Name string
}

type FileStat struct {
	Size            int64
	ModTimeUnixNano int64
}

type ImageIdentity struct {
	Size            int64
	ModTimeUnixNano int64
	ContentSHA256   string
}

type SplitPlan struct {
	CuePath, ImagePath, WorkDir string
	ImagePaths                  []string
	Tracks                      []CueTrack
	Fingerprint                 string
}

type ImageFingerprint struct {
	Path     string
	Identity ImageIdentity
}

func HashFileContent(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, contextReader{ctx: ctx, reader: file}); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func FingerprintAlbum(cuePath string, cueBytes []byte, images []ImageFingerprint) string {
	if len(images) == 1 {
		return Fingerprint(cuePath, images[0].Path, cueBytes, images[0].Identity)
	}
	cueHash := sha256.Sum256(cueBytes)
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s", cuePath, hex.EncodeToString(cueHash[:]))
	for _, image := range images {
		id := image.Identity
		fmt.Fprintf(&b, "|%s|%d|%d|%s", image.Path, id.Size, id.ModTimeUnixNano, id.ContentSHA256)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func Fingerprint(cuePath, imagePath string, cueBytes []byte, img ImageIdentity) string {
	cueHash := sha256.Sum256(cueBytes)
	cueHex := hex.EncodeToString(cueHash[:])
	payload := fmt.Sprintf("%s|%s|%s|%d|%d|%s",
		cuePath, imagePath, cueHex, img.Size, img.ModTimeUnixNano, img.ContentSHA256)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func BuildSplitPlan(dir string, sheet CueSheet, entries []DirEntry) (SplitPlan, error) {
	cueName, err := PickSingleCueFile(entries)
	if err != nil {
		return SplitPlan{}, err
	}

	return BuildSplitPlanForCue(dir, cueName, sheet, entries)
}

// BuildSplitPlanForCue builds a plan for an explicitly selected CUE.
func BuildSplitPlanForCue(dir, cueName string, sheet CueSheet, entries []DirEntry) (SplitPlan, error) {
	imageNames := sheet.ImageNames()
	if len(imageNames) == 0 {
		if name := pickSingleAudio(entries); name != "" {
			imageNames = []string{name}
		}
	}
	if len(imageNames) == 0 {
		return SplitPlan{}, ErrImageNotFound
	}
	paths := make([]string, 0, len(imageNames))
	for _, name := range imageNames {
		if err := safeImageName(name); err != nil {
			return SplitPlan{}, err
		}
		if !entryExists(entries, name) {
			return SplitPlan{}, fmt.Errorf("%w: %s", ErrImageNotFound, name)
		}
		paths = append(paths, filepath.Join(dir, name))
	}

	cuePath := ""
	if cueName != "" {
		cuePath = filepath.Join(dir, cueName)
	}

	plan := SplitPlan{
		CuePath:    cuePath,
		ImagePath:  paths[0],
		ImagePaths: paths,
		WorkDir:    dir,
		Tracks:     append([]CueTrack(nil), sheet.Tracks...),
	}
	return plan, nil
}

// SafeImageName rejects a FILE value that is not a single path segment.
func SafeImageName(name string) error {
	return safeImageName(name)
}

func safeImageName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, 0) || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("%w: %q", ErrImageNotFound, name)
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.ContainsAny(cleaned, `/\`) {
		return fmt.Errorf("%w: %q", ErrImageNotFound, name)
	}
	return nil
}

// PickSingleCueFile rejects ambiguous album directories before reading a CUE.
func PickSingleCueFile(entries []DirEntry) (string, error) {
	var cueName string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name), ".cue") {
			if cueName != "" {
				return "", ErrAmbiguousCue
			}
			cueName = e.Name
		}
	}
	return cueName, nil
}

func entryExists(entries []DirEntry, name string) bool {
	for _, e := range entries {
		if e.Name == name {
			return true
		}
	}
	return false
}

func pickSingleAudio(entries []DirEntry) string {
	var candidates []string
	for _, e := range entries {
		lower := strings.ToLower(e.Name)
		if strings.HasSuffix(lower, ".flac") || strings.HasSuffix(lower, ".wav") || strings.HasSuffix(lower, ".ape") {
			candidates = append(candidates, e.Name)
		}
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return ""
}
