package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNewerSchema means the database was written by a newer cuearr. Older
// binaries never open newer schemas (docs/compatibility.md): restore the
// backup taken before the upgrade, or run the newer release again.
var ErrNewerSchema = errors.New("database schema is newer than this cuearr")

// jobColumns is every column the current queries read or write. migrate
// checks them after the upgrade so a half-migrated file fails at startup
// instead of on the first job.
var jobColumns = []string{
	"id", "fingerprint", "cue_path", "image_path", "out_dir", "status", "engine",
	"log_text", "error_text", "import_status", "import_error", "import_requested_at",
	"import_finished_at", "attempt_count", "attempt_log", "created_at", "started_at",
	"finished_at", "available_at", "lidarr_command_id",
}

// SchemaVersion is the newest schema this binary opens and migrates to.
const SchemaVersion = 3

const schema = `
CREATE TABLE IF NOT EXISTS jobs (
	id TEXT PRIMARY KEY,
	fingerprint TEXT NOT NULL UNIQUE,
	cue_path TEXT NOT NULL,
	image_path TEXT NOT NULL,
	out_dir TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	engine TEXT NOT NULL DEFAULT '',
	log_text TEXT NOT NULL DEFAULT '',
	error_text TEXT NOT NULL DEFAULT '',
	import_status TEXT NOT NULL DEFAULT 'none',
	import_error TEXT NOT NULL DEFAULT '',
	import_requested_at TEXT,
	import_finished_at TEXT,
	attempt_count INTEGER NOT NULL DEFAULT 0,
	attempt_log TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	started_at TEXT,
	finished_at TEXT,
	available_at TEXT,
	lidarr_command_id INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs(created_at DESC);

CREATE TABLE IF NOT EXISTS settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	payload TEXT NOT NULL DEFAULT '{}'
);
`

func migrate(db *sql.DB) error {
	if err := refuseNewerSchema(db); err != nil {
		return err
	}
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	for _, migration := range []string{
		`ALTER TABLE jobs ADD COLUMN started_at TEXT`,
		`ALTER TABLE jobs ADD COLUMN finished_at TEXT`,
		`ALTER TABLE jobs ADD COLUMN attempt_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE jobs ADD COLUMN attempt_log TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE jobs ADD COLUMN import_status TEXT NOT NULL DEFAULT 'none'`,
		`ALTER TABLE jobs ADD COLUMN import_error TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE jobs ADD COLUMN import_requested_at TEXT`,
		`ALTER TABLE jobs ADD COLUMN import_finished_at TEXT`,
		`ALTER TABLE jobs ADD COLUMN available_at TEXT`,
		`ALTER TABLE jobs ADD COLUMN lidarr_command_id INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := db.Exec(migration); err != nil && !isDuplicateColumn(err) {
			return fmt.Errorf("apply migration %q: %w", migration, err)
		}
	}
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_jobs_pending_import ON jobs(status, import_status, id)`); err != nil {
		return err
	}
	if err := checkJobColumns(db); err != nil {
		return err
	}
	return recordSchemaVersion(db)
}

func refuseNewerSchema(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&n); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if n == 0 {
		return nil
	}
	var version int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version > SchemaVersion {
		return fmt.Errorf("%w: database is v%d, this binary supports up to v%d", ErrNewerSchema, version, SchemaVersion)
	}
	return nil
}

func checkJobColumns(db *sql.DB) error {
	rows, err := db.Query(`SELECT name FROM pragma_table_info('jobs')`)
	if err != nil {
		return fmt.Errorf("schema check: %w", err)
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("schema check: %w", err)
		}
		have[name] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("schema check: %w", err)
	}
	var missing []string
	for _, c := range jobColumns {
		if !have[c] {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("schema check: jobs table is missing %s", strings.Join(missing, ", "))
	}
	return nil
}

func recordSchemaVersion(db *sql.DB) error {
	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	_, err := db.Exec(
		`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?) ON CONFLICT(version) DO NOTHING`,
		SchemaVersion, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("record schema version: %w", err)
	}
	return nil
}

func isDuplicateColumn(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate column name")
}
