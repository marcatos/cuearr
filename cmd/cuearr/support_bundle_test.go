package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
)

// Every value below is a credential. None may appear in any bundle file.
var bundleSentinels = []string{
	"SENTINEL-lidarr-apikey-7f3a9",
	"SENTINEL-plex-token-c41d",
	"SENTINEL-jellyfin-apikey-88e2",
	"SENTINEL-navidrome-pass-19bb",
	"SENTINEL-oidc-client-secret-a0a0",
	"SENTINEL-webhook-secret-5150",
	"SENTINEL-webhook-pathtoken-6161",
	"SENTINEL-webhook-hmac-secret-4242",
	"$argon2id$v=19$m=65536,t=3,p=2$SENTINELsaltSENTINEL$SENTINELhashvalue",
	"SENTINEL-auth-apikey-d00d",
	"SENTINEL-session-secret-beef",
	"SENTINEL-env-apikey-feed",
	"SENTINEL-env-oidc-secret-cafe",
	"SENTINEL-env-url-pass-1234",
	"SENTINEL-url-lidarr-pass-aa11",
	"SENTINEL-url-plex-pass-bb22",
	"SENTINEL-url-jellyfin-pass-cc33",
	"SENTINEL-url-navidrome-pass-dd44",
	"SENTINEL-job-url-pass-ee55",
	"SENTINEL-url-user-ff66",
}

func seedBundleDB(t *testing.T, dir string) string {
	t.Helper()
	dbPath := filepath.Join(dir, "cuearr.db")
	store, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	settings := domain.Settings{
		WatchDirs: []string{"/watch"}, OutDir: "/out", Engine: "shntool",
		LidarrURL:     "http://SENTINEL-url-user-ff66:SENTINEL-url-lidarr-pass-aa11@lidarr:8686/",
		LidarrAPIKey:  "SENTINEL-lidarr-apikey-7f3a9",
		WebhookURL:    "https://hooks.example.com/services/SENTINEL-webhook-pathtoken-6161?secret=SENTINEL-webhook-secret-5150",
		WebhookSecret: "SENTINEL-webhook-hmac-secret-4242",
		PlexURL:       "http://plex:SENTINEL-url-plex-pass-bb22@plex:32400", PlexToken: "SENTINEL-plex-token-c41d",
		JellyfinURL: "http://jf:SENTINEL-url-jellyfin-pass-cc33@jellyfin:8096", JellyfinAPIKey: "SENTINEL-jellyfin-apikey-88e2",
		NavidromeURL: "http://nd:SENTINEL-url-navidrome-pass-dd44@navidrome:4533", NavidromeUsername: "admin",
		NavidromePassword: "SENTINEL-navidrome-pass-19bb",
		Auth: domain.AuthSettings{
			PasswordHash:     "$argon2id$v=19$m=65536,t=3,p=2$SENTINELsaltSENTINEL$SENTINELhashvalue",
			APIKey:           "SENTINEL-auth-apikey-d00d",
			OIDCEnabled:      true,
			OIDCIssuer:       "https://idp.example.com",
			OIDCClientID:     "cuearr",
			OIDCClientSecret: "SENTINEL-oidc-client-secret-a0a0",
		},
	}
	if err := store.Settings().Put(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, status := range []string{domain.JobFailed, domain.JobCompleted, domain.JobQueued, domain.JobFailed} {
		job := domain.Job{
			ID: "job-" + string(rune('a'+i)), Fingerprint: "fp-" + string(rune('a'+i)),
			CuePath: "/watch/Artist - Album/album.cue", ImagePath: "/watch/Artist - Album/album.flac",
			Status: domain.JobQueued, CreatedAt: now.Add(time.Duration(i) * time.Minute),
		}
		created, err := store.Create(ctx, job)
		if err != nil {
			t.Fatal(err)
		}
		created.Status = status
		if status == domain.JobFailed {
			msg := "lidarr import: 401 from http://SENTINEL-url-user-ff66:SENTINEL-job-url-pass-ee55@lidarr:8686/api/v1/command?apikey=SENTINEL-lidarr-apikey-7f3a9 token SENTINEL-plex-token-c41d"
			created.Error = msg
			created.ImportStatus = domain.ImportFailed
			created.ImportError = "navidrome said no to SENTINEL-navidrome-pass-19bb"
			created.AttemptCount = 1
			created.AttemptLog = []domain.JobAttempt{{Number: 1, At: now, Error: msg}}
			created.Log = "full log with SENTINEL-oidc-client-secret-a0a0"
		}
		if err := store.Update(ctx, created); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.key"), []byte("SENTINEL-session-secret-beef"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dbPath
}

func fileState(t *testing.T, path string) (time.Time, [32]byte) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime(), sha256.Sum256(data)
}

func dirListing(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func extractBundle(t *testing.T, path string) map[string][]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("not gzip: %v", err)
	}
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("bad tar: %v", err)
		}
		if !strings.HasPrefix(hdr.Name, "cuearr-support-bundle/") {
			t.Fatalf("entry outside root folder: %q", hdr.Name)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[strings.TrimPrefix(hdr.Name, "cuearr-support-bundle/")] = data
	}
	return files
}

func TestSupportBundleRedactsEverySecretAndIsReadOnly(t *testing.T) {
	dataDir := t.TempDir()
	dbPath := seedBundleDB(t, dataDir)
	t.Setenv("CUEARR_LOG_LEVEL", "debug")
	t.Setenv("CUEARR_DATA_DIR", dataDir)
	t.Setenv("CUEARR_API_KEY", "SENTINEL-env-apikey-feed")
	t.Setenv("CUEARR_OIDC_CLIENT_SECRET", "SENTINEL-env-oidc-secret-cafe")
	t.Setenv("CUEARR_SESSION_SECRET", "SENTINEL-session-secret-beef")
	t.Setenv("CUEARR_WEBHOOK_SECRET", "SENTINEL-webhook-secret-5150")
	t.Setenv("CUEARR_HTTP_ADDR", "http://admin:SENTINEL-env-url-pass-1234@0.0.0.0:8787")
	t.Setenv("CUEARR_LIDARR_URL", "http://u:SENTINEL-url-lidarr-pass-aa11@lidarr:8686")

	beforeTime, beforeSum := fileState(t, dbPath)
	beforeDir := dirListing(t, dataDir)
	out := filepath.Join(t.TempDir(), "bundle.tar.gz")
	var stdout, stderr bytes.Buffer
	if code := runSupportBundle([]string{"--db", dbPath, "--out", out, "--recent", "10"}, &stdout, &stderr); code != bundleExitOK {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}

	// 2. Database untouched: same mtime, same bytes, no new -wal/-shm files.
	afterTime, afterSum := fileState(t, dbPath)
	if !afterTime.Equal(beforeTime) || afterSum != beforeSum {
		t.Fatalf("database changed: mtime %v -> %v, sum equal=%v", beforeTime, afterTime, afterSum == beforeSum)
	}
	if got := dirListing(t, dataDir); strings.Join(got, ",") != strings.Join(beforeDir, ",") {
		t.Fatalf("data dir changed: %v -> %v", beforeDir, got)
	}

	// 1. Valid archive with the expected files and JSON shapes.
	files := extractBundle(t, out)
	for _, name := range []string{"summary.json", "settings.redacted.json", "env.redacted.json", "jobs-summary.json"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("missing %s (have %d files)", name, len(files))
		}
	}
	var summary map[string]any
	if err := json.Unmarshal(files["summary.json"], &summary); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"cuearr_version", "go_version", "os", "arch", "generated_at", "schema_version", "tools"} {
		if _, ok := summary[key]; !ok {
			t.Fatalf("summary.json missing %s", key)
		}
	}
	if summary["schema_version"].(float64) != float64(sqlite.SchemaVersion) {
		t.Fatalf("schema_version=%v", summary["schema_version"])
	}
	var settings map[string]any
	if err := json.Unmarshal(files["settings.redacted.json"], &settings); err != nil {
		t.Fatal(err)
	}
	if settings["WebhookSecret"] != domain.Redacted {
		t.Fatalf("WebhookSecret not redacted: %v", settings["WebhookSecret"])
	}
	if settings["LidarrAPIKey"] != domain.Redacted || settings["PlexToken"] != domain.Redacted || settings["Engine"] != "shntool" {
		t.Fatalf("settings not redacted as expected: LidarrAPIKey=%v PlexToken=%v Engine=%v", settings["LidarrAPIKey"], settings["PlexToken"], settings["Engine"])
	}
	var env map[string]string
	if err := json.Unmarshal(files["env.redacted.json"], &env); err != nil {
		t.Fatal(err)
	}
	if env["CUEARR_LOG_LEVEL"] != "debug" || env["CUEARR_API_KEY"] != domain.Redacted || env["CUEARR_LIDARR_URL"] != domain.Redacted {
		t.Fatalf("env=%v", env)
	}
	var jobs struct {
		Total    int            `json:"total"`
		ByStatus map[string]int `json:"by_status"`
		Recent   []struct {
			ID       string `json:"id"`
			Error    string `json:"error"`
			CueFile  string `json:"cue_file"`
			Attempts []any  `json:"attempts"`
		} `json:"recent_failed_or_rejected"`
	}
	if err := json.Unmarshal(files["jobs-summary.json"], &jobs); err != nil {
		t.Fatal(err)
	}
	if jobs.Total != 4 || jobs.ByStatus[domain.JobFailed] != 2 || len(jobs.Recent) != 2 || jobs.Recent[0].CueFile != "album.cue" || len(jobs.Recent[0].Attempts) != 1 {
		t.Fatalf("jobs summary=%+v", jobs)
	}
	if !strings.Contains(jobs.Recent[0].Error, "lidarr:8686") {
		t.Fatalf("error lost its safe context: %q", jobs.Recent[0].Error)
	}

	// 3. Zero sentinel substrings anywhere, raw or JSON-escaped.
	for name, data := range files {
		text := string(data)
		for _, secret := range bundleSentinels {
			escaped, _ := json.Marshal(secret)
			if strings.Contains(text, secret) || strings.Contains(text, strings.Trim(string(escaped), "\"")) {
				t.Errorf("%s leaks %q", name, secret)
			}
		}
		if strings.Contains(text, "SENTINEL") {
			t.Errorf("%s contains a SENTINEL fragment", name)
		}
	}
}

func TestSupportBundleExitCodes(t *testing.T) {
	dir := t.TempDir()
	dbPath := seedBundleDB(t, dir)
	var stdout, stderr bytes.Buffer
	if code := runSupportBundle([]string{"--bogus"}, &stdout, &stderr); code != bundleExitUsage {
		t.Fatalf("bad flag exit=%d", code)
	}
	if code := runSupportBundle([]string{"--db", dbPath, "extra"}, &stdout, &stderr); code != bundleExitUsage {
		t.Fatalf("positional exit=%d", code)
	}
	if code := runSupportBundle([]string{"--db", dbPath, "--recent", "-1"}, &stdout, &stderr); code != bundleExitUsage {
		t.Fatalf("negative recent exit=%d", code)
	}
	missing := filepath.Join(dir, "missing.db")
	if code := runSupportBundle([]string{"--db", missing, "--out", filepath.Join(dir, "a.tar.gz")}, &stdout, &stderr); code != bundleExitRuntime {
		t.Fatalf("missing db exit=%d", code)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("missing database must not be created")
	}
	existing := filepath.Join(dir, "exists.tar.gz")
	if err := os.WriteFile(existing, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := runSupportBundle([]string{"--db", dbPath, "--out", existing}, &stdout, &stderr); code != bundleExitRuntime {
		t.Fatalf("existing out exit=%d", code)
	}
	if data, _ := os.ReadFile(existing); string(data) != "keep" {
		t.Fatal("existing archive overwritten")
	}
}

func TestRedactURLAndSecretKeys(t *testing.T) {
	if got := domain.RedactURL("https://u:p4ss@h:1/x?apikey=abcd&b=c", false); strings.Contains(got, "p4ss") || strings.Contains(got, "abcd") || !strings.Contains(got, "h:1/x") {
		t.Fatalf("got %q", got)
	}
	if got := domain.RedactURL("https://hooks.example.com/services/T0/B0/XYZ", true); strings.Contains(got, "XYZ") {
		t.Fatalf("got %q", got)
	}
	for _, k := range []string{"LidarrAPIKey", "PlexToken", "password_hash", "oidc_client_secret", "NavidromePassword", "CUEARR_SESSION_SECRET", "api_key"} {
		if !domain.IsSecretKey(k) {
			t.Errorf("%s must be secret", k)
		}
	}
	for _, k := range []string{"PlexSection", "Engine", "NavidromeUsername", "WatchDirs"} {
		if domain.IsSecretKey(k) {
			t.Errorf("%s must not be secret", k)
		}
	}
}
