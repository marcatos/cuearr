package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
)

// Exit codes of "cuearr support-bundle", matching docs/compatibility.md.
const (
	bundleExitOK      = 0 // archive created
	bundleExitRuntime = 1 // database unreadable, output not writable, ...
	bundleExitUsage   = 2 // bad flags or arguments
)

const bundleRoot = "cuearr-support-bundle"

// safeEnv are CUEARR_* variables whose values are shown. Every other CUEARR_*
// variable is listed by name with a redacted value, so a new secret-bearing
// variable can never leak by default.
var safeEnv = map[string]bool{
	"CUEARR_COOKIE_SECURE": true, "CUEARR_DATA_DIR": true, "CUEARR_DB_PATH": true,
	"CUEARR_ENGINE": true, "CUEARR_HTTP_ADDR": true, "CUEARR_LOG_LEVEL": true,
	"CUEARR_OUT_DIR": true, "CUEARR_WATCH_DIRS": true, "CUEARR_REQUIRE_SHNTOOL": true,
}

type bundleSummary struct {
	CuearrVersion string            `json:"cuearr_version"`
	GoVersion     string            `json:"go_version"`
	OS            string            `json:"os"`
	Arch          string            `json:"arch"`
	GeneratedAt   string            `json:"generated_at"`
	SchemaVersion int               `json:"schema_version"`
	SchemaSupport int               `json:"schema_supported"`
	Tools         map[string]string `json:"tools"`
}

type bundleJob struct {
	ID           string              `json:"id"`
	Status       string              `json:"status"`
	Engine       string              `json:"engine,omitempty"`
	AlbumFolder  string              `json:"album_folder,omitempty"`
	CueFile      string              `json:"cue_file,omitempty"`
	ImageFile    string              `json:"image_file,omitempty"`
	Error        string              `json:"error,omitempty"`
	ImportStatus string              `json:"import_status,omitempty"`
	ImportError  string              `json:"import_error,omitempty"`
	AttemptCount int                 `json:"attempt_count"`
	Attempts     []domain.JobAttempt `json:"attempts"`
	CreatedAt    string              `json:"created_at,omitempty"`
	StartedAt    string              `json:"started_at,omitempty"`
	FinishedAt   string              `json:"finished_at,omitempty"`
}

type bundleJobs struct {
	Total          int            `json:"total"`
	ByStatus       map[string]int `json:"by_status"`
	ByImportStatus map[string]int `json:"by_import_status"`
	RecentLimit    int            `json:"recent_limit"`
	RecentProblems []bundleJob    `json:"recent_failed_or_rejected"`
}

func defaultBundleDB() string {
	if p := os.Getenv("CUEARR_DB_PATH"); p != "" {
		return p
	}
	if d := os.Getenv("CUEARR_DATA_DIR"); d != "" {
		return filepath.Join(d, "cuearr.db")
	}
	return "/data/cuearr.db"
}

func runSupportBundle(args []string, stdout, stderr io.Writer) int {
	now := time.Now().UTC()
	fs := flag.NewFlagSet("support-bundle", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dbPath := fs.String("db", defaultBundleDB(), "SQLite database to read (opened read-only)")
	out := fs.String("out", "", "archive to create (default cuearr-support-bundle-<UTC timestamp>.tar.gz)")
	recent := fs.Int("recent", 50, "number of recent failed or rejected jobs to include")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: cuearr support-bundle [--db PATH] [--out FILE.tar.gz] [--recent N]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return bundleExitOK
		}
		return bundleExitUsage
	}
	if fs.NArg() != 0 || *recent < 0 || strings.TrimSpace(*dbPath) == "" {
		fs.Usage()
		return bundleExitUsage
	}
	if *out == "" {
		*out = "cuearr-support-bundle-" + now.Format("20060102T150405Z") + ".tar.gz"
	}
	files, err := buildSupportBundle(context.Background(), *dbPath, *recent, now, os.Environ())
	if err != nil {
		fmt.Fprintf(stderr, "support-bundle: %v\n", err)
		return bundleExitRuntime
	}
	if err := writeBundleArchive(*out, files, now); err != nil {
		fmt.Fprintf(stderr, "support-bundle: %v\n", err)
		return bundleExitRuntime
	}
	fmt.Fprintf(stdout, "support bundle written to %s\n", *out)
	return bundleExitOK
}

type bundleFile struct {
	name string
	data []byte
}

func buildSupportBundle(ctx context.Context, dbPath string, recent int, now time.Time, environ []string) ([]bundleFile, error) {
	db, err := sqlite.OpenReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var secrets []string
	settingsDoc, settings, err := redactedSettings(ctx, db, &secrets)
	if err != nil {
		return nil, err
	}
	secrets = append(secrets, settings.SecretValues()...)
	envDoc := redactedEnv(environ, &secrets)

	schema, err := schemaVersion(ctx, db)
	if err != nil {
		return nil, err
	}
	jobs, err := jobsSummary(ctx, db, recent)
	if err != nil {
		return nil, err
	}
	summary := bundleSummary{
		CuearrVersion: version, GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		GeneratedAt: now.Format(time.RFC3339), SchemaVersion: schema, SchemaSupport: sqlite.SchemaVersion,
		Tools: toolVersions(ctx),
	}
	docs := []struct {
		name string
		v    any
	}{
		{"summary.json", summary},
		{"settings.redacted.json", settingsDoc},
		{"env.redacted.json", envDoc},
		{"jobs-summary.json", jobs},
	}
	files := make([]bundleFile, 0, len(docs))
	for _, d := range docs {
		data, err := json.MarshalIndent(d.v, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", d.name, err)
		}
		// Defense in depth: any secret value that reached free text (an error
		// message, a URL in a log line) is scrubbed from every file.
		scrubbed := domain.ScrubText(string(data), secrets)
		files = append(files, bundleFile{name: d.name, data: append([]byte(scrubbed), '\n')})
	}
	return files, nil
}

func redactedSettings(ctx context.Context, db *sql.DB, secrets *[]string) (any, domain.Settings, error) {
	var payload string
	err := db.QueryRowContext(ctx, "SELECT payload FROM settings WHERE id = 1").Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) || (err != nil && strings.Contains(err.Error(), "no such table")) {
		return map[string]any{}, domain.Settings{}, nil
	}
	if err != nil {
		return nil, domain.Settings{}, fmt.Errorf("read settings: %w", err)
	}
	var settings domain.Settings
	_ = json.Unmarshal([]byte(payload), &settings)
	var raw any
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		// Unparseable payload: never echo it, it may hold credentials.
		return map[string]any{"error": "settings payload is not valid JSON"}, settings, nil
	}
	return domain.RedactSecretsJSON(raw, secrets), settings, nil
}

func redactedEnv(environ []string, secrets *[]string) map[string]string {
	out := map[string]string{}
	for _, kv := range environ {
		name, value, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(name, "CUEARR_") {
			continue
		}
		if !safeEnv[name] || domain.IsSecretKey(name) {
			if value != "" {
				*secrets = append(*secrets, value)
			}
			out[name] = domain.Redacted
			continue
		}
		*secrets = append(*secrets, domain.URLSecrets(value, false)...)
		out[name] = domain.RedactURL(value, false)
	}
	return out
}

func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'").Scan(&n); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	if n == 0 {
		return 0, nil
	}
	var v int
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&v); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return v, nil
}

const recentProblemsQuery = "SELECT id, status, engine, cue_path, image_path, error_text, import_status, import_error, " +
	"attempt_count, attempt_log, created_at, COALESCE(started_at, ''), COALESCE(finished_at, '') FROM jobs " +
	"WHERE status = 'failed' OR import_status IN ('failed', 'rejected') OR error_text <> '' " +
	"ORDER BY created_at DESC LIMIT ?"

func jobsSummary(ctx context.Context, db *sql.DB, recent int) (bundleJobs, error) {
	out := bundleJobs{ByStatus: map[string]int{}, ByImportStatus: map[string]int{}, RecentLimit: recent, RecentProblems: []bundleJob{}}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'jobs'").Scan(&n); err != nil {
		return out, fmt.Errorf("read jobs: %w", err)
	}
	if n == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT status, import_status, COUNT(*) FROM jobs GROUP BY status, import_status")
	if err != nil {
		return out, fmt.Errorf("count jobs: %w", err)
	}
	for rows.Next() {
		var status, importStatus string
		var count int
		if err := rows.Scan(&status, &importStatus, &count); err != nil {
			rows.Close()
			return out, err
		}
		out.ByStatus[status] += count
		out.ByImportStatus[importStatus] += count
		out.Total += count
	}
	rows.Close()
	if recent == 0 {
		return out, nil
	}
	rows, err = db.QueryContext(ctx, recentProblemsQuery, recent)
	if err != nil {
		return out, fmt.Errorf("read recent jobs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var j bundleJob
		var cue, image, attempts string
		if err := rows.Scan(&j.ID, &j.Status, &j.Engine, &cue, &image, &j.Error, &j.ImportStatus, &j.ImportError,
			&j.AttemptCount, &attempts, &j.CreatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
			return out, err
		}
		j.AlbumFolder = filepath.Base(filepath.Dir(cue))
		j.CueFile = filepath.Base(cue)
		j.ImageFile = filepath.Base(image)
		j.Error = scrubFreeText(j.Error, cue, image)
		j.ImportError = scrubFreeText(j.ImportError, cue, image)
		if err := json.Unmarshal([]byte(attempts), &j.Attempts); err != nil || j.Attempts == nil {
			j.Attempts = []domain.JobAttempt{}
		}
		for i := range j.Attempts {
			j.Attempts[i].Error = scrubFreeText(j.Attempts[i].Error, cue, image)
		}
		out.RecentProblems = append(out.RecentProblems, j)
	}
	return out, rows.Err()
}

// scrubFreeText shortens absolute album paths to base names and strips
// credentials (userinfo, query values, path) from any URL in an error text.
func scrubFreeText(text, cue, image string) string {
	for _, p := range []string{cue, image, filepath.Dir(cue)} {
		if len(p) > 1 {
			text = strings.ReplaceAll(text, p, filepath.Base(p))
		}
	}
	for _, f := range strings.Fields(text) {
		trimmed := strings.Trim(f, "\"'()<>,;")
		if strings.Contains(trimmed, "://") {
			text = strings.ReplaceAll(text, trimmed, domain.RedactURL(trimmed, true))
		}
	}
	return text
}

func toolVersions(ctx context.Context) map[string]string {
	out := map[string]string{}
	for _, tool := range []struct{ name, arg string }{{"shntool", "-v"}, {"flac", "--version"}, {"metaflac", "--version"}} {
		path, err := exec.LookPath(tool.name)
		if err != nil {
			out[tool.name] = "not found"
			continue
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		raw, _ := exec.CommandContext(c, path, tool.arg).CombinedOutput()
		cancel()
		line := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0])
		if line == "" {
			line = "present"
		}
		out[tool.name] = line
	}
	return out
}

// writeBundleArchive creates path (never overwriting) as a gzip tar with one
// root folder and files in name order.
func writeBundleArchive(path string, files []bundleFile, now time.Time) (err error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.ModTime = now
	tw := tar.NewWriter(gz)
	sorted := append([]bundleFile(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].name < sorted[j].name })
	if err := tw.WriteHeader(&tar.Header{Name: bundleRoot + "/", Typeflag: tar.TypeDir, Mode: 0o755, ModTime: now}); err != nil {
		return err
	}
	for _, file := range sorted {
		hdr := &tar.Header{Name: bundleRoot + "/" + file.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(file.data)), ModTime: now}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(file.data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create archive: %w", err)
	}
	if _, err = f.Write(buf.Bytes()); err != nil {
		f.Close()
		os.Remove(path)
		return fmt.Errorf("write archive: %w", err)
	}
	if err = f.Close(); err != nil {
		os.Remove(path)
		return fmt.Errorf("write archive: %w", err)
	}
	return nil
}
