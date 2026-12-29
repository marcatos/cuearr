package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Sidecar size caps. A larger file is skipped, never truncated.
const (
	MaxSidecarArtworkBytes = 25 << 20
	MaxSidecarLogBytes     = 5 << 20
	// maxSidecarFiles bounds how many sidecars one album may carry.
	maxSidecarFiles = 32
	// sidecarStagingDir holds copied sidecars inside the job staging directory,
	// apart from split work files.
	sidecarStagingDir = ".cuearr-sidecars"
)

// sidecarArtwork is the case-insensitive allowlist of artwork file names.
var sidecarArtwork = map[string]bool{
	"cover.jpg": true, "cover.jpeg": true, "cover.png": true,
	"folder.jpg": true, "folder.jpeg": true, "folder.png": true,
	"front.jpg": true, "front.jpeg": true, "front.png": true,
	"album.jpg": true, "album.png": true,
}

// SidecarSkip is one candidate file that was not copied, with the reason.
type SidecarSkip struct {
	Name   string
	Reason string
}

// SidecarResult lists the sidecars staged for publication and those skipped.
type SidecarResult struct {
	// Dir is the staging directory that holds the copied files.
	Dir     string
	Copied  []string
	Skipped []SidecarSkip
}

// sidecarLimit returns the size cap for an allowlisted name, or 0 when the
// name is not a sidecar. Audio, .cue, scripts and every other name return 0.
func sidecarLimit(name string) int64 {
	lower := strings.ToLower(name)
	if sidecarArtwork[lower] {
		return MaxSidecarArtworkBytes
	}
	switch filepath.Ext(lower) {
	case ".log", ".accurip":
		return MaxSidecarLogBytes
	}
	return 0
}

// StageSidecars copies allowlisted artwork and rip logs from the immediate
// source directory (never recursive) into staging/.cuearr-sidecars. Only
// regular files are taken: symlinks, directories, devices, FIFOs, sockets and
// hidden dot-files are skipped, as is any name in reserved (case-insensitive,
// e.g. the split track names). A file that is oversized, unreadable or
// changes type between the check and the open is skipped and reported; it
// never fails the job. Copies are written 0644 so nothing published is
// executable.
func StageSidecars(sourceDir, staging string, reserved []string) (SidecarResult, error) {
	return selectSidecars(sourceDir, filepath.Join(staging, sidecarStagingDir), reserved, false, false)
}

// PreviewSidecars applies exactly the rules of StageSidecars to sourceDir and
// reports which files would be copied and which skipped, without writing
// anything. "cuearr check" uses it; the result's Dir is empty.
func PreviewSidecars(sourceDir string, reserved []string) (SidecarResult, error) {
	return selectSidecars(sourceDir, "", reserved, true, false)
}

// StageSidecarsWithArtwork includes recognized artwork folders when enabled.
func StageSidecarsWithArtwork(sourceDir, staging string, reserved []string, artworkDirs bool) (SidecarResult, error) {
	return selectSidecars(sourceDir, filepath.Join(staging, sidecarStagingDir), reserved, false, artworkDirs)
}

// PreviewSidecarsWithArtwork is the read-only equivalent.
func PreviewSidecarsWithArtwork(sourceDir string, reserved []string, artworkDirs bool) (SidecarResult, error) {
	return selectSidecars(sourceDir, "", reserved, true, artworkDirs)
}

func artworkDirName(name string) bool {
	switch strings.ToLower(name) {
	case "artwork", "art", "scans", "covers", "booklet":
		return true
	}
	return false
}

// sidecarPath permits a root-level sidecar or a safe relative path within a
// recognized artwork folder. Manifest paths use native separators on disk.
func sidecarPath(name string) bool {
	if !filepath.IsLocal(name) || filepath.Clean(name) != name ||
		(strings.Contains(name, "\\") && filepath.Separator != '\\') {
		return false
	}
	parts := strings.Split(filepath.ToSlash(name), "/")
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return len(parts) == 1 || (len(parts) <= 5 && artworkDirName(parts[0]))
}

func sidecarRule(name string) (int64, func([]byte) bool, string) {
	if !sidecarPath(name) {
		return 0, nil, ""
	}
	if filepath.Base(name) == name {
		limit := sidecarLimit(name)
		if sidecarArtwork[strings.ToLower(name)] {
			return limit, isImageMagic, "not a JPEG or PNG image"
		}
		return limit, nil, ""
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png":
		return MaxSidecarArtworkBytes, isImageMagic, "not a JPEG or PNG image"
	case ".pdf":
		return MaxSidecarArtworkBytes, func(head []byte) bool { return bytes.HasPrefix(head, []byte("%PDF-")) }, "not a PDF"
	case ".tif", ".tiff":
		return MaxSidecarArtworkBytes, func(head []byte) bool {
			return bytes.HasPrefix(head, []byte{'I', 'I', 42, 0}) || bytes.HasPrefix(head, []byte{'M', 'M', 0, 42})
		}, "not a TIFF image"
	}
	return 0, nil, ""
}

// selectSidecars is the shared allowlist walk. With preview set, every check
// that copySidecar makes is run (same file, image signature) but nothing is
// created; otherwise files are copied into dir.
func selectSidecars(sourceDir, dir string, reserved []string, preview, artworkDirs bool) (SidecarResult, error) {
	res := SidecarResult{Dir: dir}
	root, err := os.OpenRoot(sourceDir)
	if err != nil {
		return res, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return res, fmt.Errorf("read sidecar source %q: %w", sourceDir, err)
	}
	taken := map[string]bool{strings.ToLower(publicationFile): true}
	for _, name := range reserved {
		taken[strings.ToLower(filepath.Base(name))] = true
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	// Root-level sidecars retain priority under the existing total file cap.
	if artworkDirs {
		for _, entry := range entries {
			if !entry.IsDir() || !artworkDirName(entry.Name()) {
				continue
			}
			err := fs.WalkDir(root.FS(), entry.Name(), func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				name := filepath.FromSlash(path)
				if !sidecarPath(name) {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					if len(strings.Split(path, "/")) >= 5 {
						return fs.SkipDir
					}
					return nil
				}
				if limit, _, _ := sidecarRule(name); limit > 0 {
					names = append(names, name)
				}
				return nil
			})
			if err != nil {
				res.Skipped = append(res.Skipped, SidecarSkip{entry.Name(), "artwork directory unreadable"})
			}
		}
	}
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		limit, signature, badSignature := sidecarRule(name)
		if limit == 0 {
			continue
		}
		if taken[strings.ToLower(name)] || taken[strings.ToLower(strings.Split(filepath.ToSlash(name), "/")[0])] {
			res.Skipped = append(res.Skipped, SidecarSkip{name, "name collides with a published file"})
			continue
		}
		if len(res.Copied) >= maxSidecarFiles {
			res.Skipped = append(res.Skipped, SidecarSkip{name, fmt.Sprintf("more than %d sidecar files", maxSidecarFiles)})
			continue
		}
		info, err := root.Lstat(name)
		if err != nil {
			res.Skipped = append(res.Skipped, SidecarSkip{name, "stat failed"})
			continue
		}
		if !info.Mode().IsRegular() {
			res.Skipped = append(res.Skipped, SidecarSkip{name, "not a regular file"})
			continue
		}
		if info.Size() > limit {
			res.Skipped = append(res.Skipped, SidecarSkip{name, fmt.Sprintf("larger than %d MiB", limit>>20)})
			continue
		}
		if !preview {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(res.Dir, name)), 0o755); err != nil {
				return res, fmt.Errorf("create sidecar staging: %w", err)
			}
		}
		var reason string
		if preview {
			reason = probeSidecar(root, name, info, signature, badSignature)
		} else {
			reason = copySidecar(root, name, filepath.Join(res.Dir, name), info, limit, signature, badSignature)
		}
		if reason != "" {
			res.Skipped = append(res.Skipped, SidecarSkip{name, reason})
			continue
		}
		taken[strings.ToLower(name)] = true
		res.Copied = append(res.Copied, name)
	}
	return res, nil
}

// isImageMagic reports whether head starts with a JPEG or PNG signature.
func isImageMagic(head []byte) bool {
	return bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}) ||
		bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
}

// copySidecar returns "" on success or a skip reason. The opened file must be
// the same regular file that Lstat saw, so a swap to a symlink is refused.
// Artwork must start with an allowed file signature.
func copySidecar(root *os.Root, src, dst string, seen os.FileInfo, limit int64, signature func([]byte) bool, badSignature string) string {
	in, err := root.Open(src)
	if err != nil {
		return "open failed"
	}
	defer in.Close()
	opened, err := in.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(seen, opened) {
		return "file changed while copying"
	}
	var head []byte
	if signature != nil {
		head = make([]byte, 8)
		n, err := io.ReadFull(in, head)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return "read failed"
		}
		head = head[:n]
		if !signature(head) {
			return badSignature
		}
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "create copy failed"
	}
	n, copyErr := io.Copy(out, io.MultiReader(bytes.NewReader(head), io.LimitReader(in, limit+1-int64(len(head)))))
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr); err != nil || n > limit {
		_ = os.Remove(dst)
		if n > limit {
			return fmt.Sprintf("larger than %d MiB", limit>>20)
		}
		return "copy failed"
	}
	return ""
}

// probeSidecar runs the read-side checks of copySidecar (same regular file
// as Lstat saw, allowed signature for artwork) and returns "" or the skip
// reason copySidecar would give. It never writes.
func probeSidecar(root *os.Root, src string, seen os.FileInfo, signature func([]byte) bool, badSignature string) string {
	in, err := root.Open(src)
	if err != nil {
		return "open failed"
	}
	defer in.Close()
	opened, err := in.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(seen, opened) {
		return "file changed while copying"
	}
	if signature == nil {
		return ""
	}
	head := make([]byte, 8)
	n, err := io.ReadFull(in, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "read failed"
	}
	if !signature(head[:n]) {
		return badSignature
	}
	return ""
}

// sidecarLog renders the job log lines for a sidecar result.
func sidecarLog(res SidecarResult) string {
	var b strings.Builder
	if len(res.Copied) > 0 {
		b.WriteString("sidecar files copied:\n")
		for _, name := range res.Copied {
			b.WriteString("- " + name + "\n")
		}
	}
	for _, s := range res.Skipped {
		b.WriteString(fmt.Sprintf("sidecar skipped: %s (%s)\n", s.Name, s.Reason))
	}
	return strings.TrimSpace(b.String())
}
