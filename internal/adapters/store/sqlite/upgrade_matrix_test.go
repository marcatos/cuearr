package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/store/sqlite"
	"github.com/marcatos/cuearr/internal/domain"
)

// schemaFixtures maps every file in testdata/schemas to the releases whose
// fresh install wrote that exact schema (#39). A release missing from this
// table fails TestSchemaFixturesCoverEveryRelease.
var schemaFixtures = []struct {
	file     string
	releases []string
}{
	{"v0.1.0.sql", []string{"0.1.0"}},
	{"v0.2.0.sql", []string{"0.2.0", "0.3.0", "0.4.0"}},
	{"v0.5.0.sql", []string{"0.5.0"}},
	{"v0.5.1.sql", []string{"0.5.1"}},
	{"schema-v1.sql", []string{"0.6.0", "0.6.1", "0.7.0", "0.8.0", "0.8.1", "0.9.0"}},
	{"schema-v2.sql", []string{"0.10.0", "0.10.1"}},
	{"schema-v3.sql", []string{"0.10.2", "0.10.3", "0.10.4", "0.11.0", "0.12.0", "0.12.1", "0.12.2", "0.12.3", "0.13.0", "1.0.0"}},
}

func schemasDir() string { return filepath.Join("..", "..", "..", "..", "testdata", "schemas") }

func TestSchemaFixturesCoverEveryRelease(t *testing.T) {
	changelog, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, f := range schemaFixtures {
		for _, r := range f.releases {
			covered[r] = true
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\]`).FindAllStringSubmatch(string(changelog), -1) {
		if !covered[m[1]] {
			t.Errorf("release %s has no schema fixture: add it to schemaFixtures (and a new testdata/schemas file if the schema changed)", m[1])
		}
	}
	files, err := filepath.Glob(filepath.Join(schemasDir(), "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(schemaFixtures) {
		t.Errorf("testdata/schemas has %d files, schemaFixtures lists %d", len(files), len(schemaFixtures))
	}
}

// TestNewestFixtureMatchesCurrentSchema fails when SchemaVersion or the jobs
// table changes without a new fixture for the release that ships it.
func TestNewestFixtureMatchesCurrentSchema(t *testing.T) {
	newest := schemaFixtures[len(schemaFixtures)-1].file
	fixture := buildFixture(t, newest)
	fresh := filepath.Join(t.TempDir(), "fresh.db")
	store, err := sqlite.Open(fresh)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if a, b := columns(t, fixture), columns(t, fresh); !reflect.DeepEqual(a, b) {
		t.Fatalf("%s columns %v, current schema %v", newest, a, b)
	}
	if v := maxVersion(t, fixture); v != sqlite.SchemaVersion {
		t.Fatalf("%s records schema v%d, binary is v%d", newest, v, sqlite.SchemaVersion)
	}
}

// TestUpgradeMatrix restores every released schema the way an operator does
// (verified restore into a fresh data dir), then runs startup: migrations,
// schema check and running-job recovery. No row or setting may change except
// the documented recovery of interrupted running jobs.
func TestUpgradeMatrix(t *testing.T) {
	for _, f := range schemaFixtures {
		t.Run(strings.TrimSuffix(f.file, ".sql"), func(t *testing.T) {
			ctx := context.Background()
			backup := buildFixture(t, f.file)
			before := dumpJobs(t, backup)
			settingsBefore := settingsPayload(t, backup)
			if len(before) < 8 {
				t.Fatalf("fixture has %d jobs, want every state", len(before))
			}

			live := filepath.Join(t.TempDir(), "data", "cuearr.db")
			if err := os.MkdirAll(filepath.Dir(live), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := sqlite.RestoreFile(ctx, backup, live); err != nil {
				t.Fatalf("restore: %v", err)
			}
			store, err := sqlite.Open(live)
			if err != nil {
				t.Fatalf("open (migrate): %v", err)
			}
			if v, err := store.SchemaVersion(ctx); err != nil || v != sqlite.SchemaVersion {
				t.Fatalf("schema=%d err=%v", v, err)
			}
			running := 0
			for _, row := range before {
				if row["status"] == domain.JobRunning {
					running++
				}
			}
			recovered, err := store.RecoverRunning(ctx)
			if err != nil || int(recovered) != running {
				t.Fatalf("recovered=%d want %d err=%v", recovered, running, err)
			}
			store.Close()

			after := dumpJobs(t, live)
			if len(after) != len(before) {
				t.Fatalf("jobs: %d before, %d after", len(before), len(after))
			}
			for id, old := range before {
				got := after[id]
				for col, want := range old {
					if old["status"] == domain.JobRunning && recoveryCleared(col) {
						continue
					}
					if !reflect.DeepEqual(got[col], want) {
						t.Errorf("%s.%s: %v -> %v", id, col, want, got[col])
					}
				}
				for col, def := range addedDefaults {
					if _, existed := old[col]; !existed && !reflect.DeepEqual(got[col], def) {
						t.Errorf("%s.%s added as %v, want default %v", id, col, got[col], def)
					}
				}
			}
			if got := settingsPayload(t, live); got != settingsBefore {
				t.Errorf("settings payload changed:\n%s\n%s", settingsBefore, got)
			}

			// Re-open: migrations are idempotent and the store answers every query.
			store, err = sqlite.Open(live)
			if err != nil {
				t.Fatalf("reopen: %v", err)
			}
			defer store.Close()
			checkQueries(t, store, before)
			if err := integrity(live); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOpenRefusesNewerSchema(t *testing.T) {
	path := buildFixture(t, schemaFixtures[len(schemaFixtures)-1].file)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, '2027-01-01T00:00:00Z')`, sqlite.SchemaVersion+1); err != nil {
		t.Fatal(err)
	}
	db.Close()
	before := dumpJobs(t, path)
	if _, err := sqlite.Open(path); !errors.Is(err, sqlite.ErrNewerSchema) {
		t.Fatalf("open newer schema: err=%v, want ErrNewerSchema", err)
	}
	if after := dumpJobs(t, path); !reflect.DeepEqual(before, after) {
		t.Fatal("refused open still changed the database")
	}
}

func TestOpenRejectsJobsTableMissingColumnsItCannotAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "odd.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE jobs (id TEXT PRIMARY KEY, status TEXT, created_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	_, err = sqlite.Open(path)
	if err == nil || !strings.Contains(err.Error(), "schema check") || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("err=%v, want schema check naming fingerprint", err)
	}
}

// addedDefaults is what the migrations put in a column an older schema lacked.
var addedDefaults = map[string]any{
	"attempt_count":       int64(0),
	"attempt_log":         "[]",
	"import_status":       "none",
	"import_error":        "",
	"import_requested_at": nil,
	"import_finished_at":  nil,
	"available_at":        nil,
	"lidarr_command_id":   int64(0),
}

func recoveryCleared(col string) bool {
	switch col {
	case "status", "started_at", "finished_at", "error_text", "log_text":
		return true
	}
	return false
}

func checkQueries(t *testing.T, store *sqlite.Store, before map[string]map[string]any) {
	t.Helper()
	ctx := context.Background()
	jobs, err := store.List(ctx, 1000)
	if err != nil || len(jobs) != len(before) {
		t.Fatalf("List: %d jobs err=%v", len(jobs), err)
	}
	byStatus := map[string]int{}
	for _, j := range jobs {
		byStatus[j.Status]++
		if j.CreatedAt.IsZero() || j.ImportStatus == "" {
			t.Errorf("job %s decoded badly: %+v", j.ID, j)
		}
		got, err := store.FindByFingerprint(ctx, j.Fingerprint)
		if err != nil || got.ID != j.ID {
			t.Errorf("FindByFingerprint(%s)=%s err=%v", j.Fingerprint, got.ID, err)
		}
	}
	if byStatus[domain.JobRunning] != 0 {
		t.Errorf("%d jobs still running after recovery", byStatus[domain.JobRunning])
	}
	if byStatus[domain.JobQueued] < 3 || byStatus[domain.JobCompleted] < 5 || byStatus[domain.JobFailed] != 1 {
		t.Errorf("status counts %v", byStatus)
	}

	// Dedup: a re-detected album with a known fingerprint is a conflict.
	dup := domain.Job{ID: "dup", Fingerprint: "fp-05-completed", CuePath: "/x.cue", ImagePath: "/x.flac", Status: domain.JobQueued, CreatedAt: time.Now().UTC()}
	if _, err := store.Create(ctx, dup); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate fingerprint: err=%v, want ErrConflict", err)
	}

	publishing, err := store.ListPublishing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, hadPublishing := before["job-04-publishing"]
	if hadPublishing != (len(publishing) == 1) {
		t.Errorf("publishing jobs %d (fixture had one: %v)", len(publishing), hadPublishing)
	}

	pending, err := store.ListPendingImports(ctx, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) == 0 {
		t.Error("no completed job is eligible for import after upgrade")
	}

	// The queue still drains in order: the oldest queued job is claimed first.
	claimed, err := store.ClaimNextQueued(ctx, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || claimed.ID != "job-01-queued" {
		t.Errorf("ClaimNextQueued=%s err=%v", claimed.ID, err)
	}

	settings, err := store.Settings().Get(ctx)
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if len(settings.WatchDirs) == 0 || settings.OutDir != "/out" || settings.Auth.PasswordHash == "" || settings.MaxAttempts() < 1 {
		t.Errorf("settings decoded badly: watch=%v out=%q", settings.WatchDirs, settings.OutDir)
	}

	// New writes that use every current column still work.
	fresh := domain.Job{ID: "post-upgrade", Fingerprint: "fp-post", CuePath: "/w/a.cue", ImagePath: "/w/a.flac", Status: domain.JobCompleted,
		CreatedAt: time.Now().UTC(), AttemptCount: 1, AttemptLog: []domain.JobAttempt{{Number: 1, At: time.Now().UTC().Truncate(time.Second)}},
		ImportStatus: domain.ImportRequested, ImportRequestedAt: time.Now().UTC(), LidarrCommandID: 9}
	if _, err := store.Create(ctx, fresh); err != nil {
		t.Errorf("create after upgrade: %v", err)
	}
}

func buildFixture(t *testing.T, name string) string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(schemasDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), strings.TrimSuffix(name, ".sql")+".db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(script)); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return path
}

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func dumpJobs(t *testing.T, path string) map[string]map[string]any {
	t.Helper()
	db := openRaw(t, path)
	defer db.Close()
	rows, err := db.Query(`SELECT * FROM jobs`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			row[c] = vals[i]
		}
		out[fmt.Sprint(row["id"])] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func settingsPayload(t *testing.T, path string) string {
	t.Helper()
	db := openRaw(t, path)
	defer db.Close()
	var payload string
	if err := db.QueryRow(`SELECT payload FROM settings WHERE id = 1`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func columns(t *testing.T, path string) []string {
	t.Helper()
	db := openRaw(t, path)
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM pragma_table_info('jobs')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func maxVersion(t *testing.T, path string) int {
	t.Helper()
	db := openRaw(t, path)
	defer db.Close()
	var v int
	if err := db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func integrity(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	var res string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return fmt.Errorf("integrity_check: %s", res)
	}
	return nil
}
