# Released SQLite schemas

One SQL script per schema a cuearr release created on a fresh install, each populated with jobs in every state that release knew and a settings payload of its era (secrets are placeholders). Reconstructed from `internal/adapters/store/sqlite/migrate.go` at the tags.

| File | Releases | Shape |
|---|---|---|
| `v0.1.0.sql` | v0.1.0 | first schema, no attempts/import columns, no `schema_migrations` |
| `v0.2.0.sql` | v0.2.0–v0.4.0 | + `attempt_count`, `attempt_log` |
| `v0.5.0.sql` | v0.5.0 | + Lidarr import columns |
| `v0.5.1.sql` | v0.5.1 | + `idx_jobs_pending_import`, `publishing` state |
| `schema-v1.sql` | v0.6.0–v0.9.0 | + `schema_migrations` (v1) |
| `schema-v2.sql` | v0.10.0–v0.10.1 | + `available_at` (v2) |
| `schema-v3.sql` | v0.10.2–v0.11.0 | + `lidarr_command_id` (v3, current) |

Used by `internal/adapters/store/sqlite/upgrade_matrix_test.go` and `cmd/cuearr/schema_fixtures_e2e_test.go`. A release that is not in the `schemaFixtures` table fails CI; a schema change without a new fixture fails `TestNewestFixtureMatchesCurrentSchema`.
