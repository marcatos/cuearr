# SQLite backup, restore, and migrations

Cuearr keeps its queue and settings in `cuearr.db` inside `data_dir` (Docker: `/data/cuearr.db`). The file is ordinary SQLite. Do not copy it with `cp` while `cuearr serve` is running; a hot copy can tear a write.

## Backup

`backup` opens the database and writes a consistent snapshot with SQLite `VACUUM INTO`. The destination file must not already exist.

```bash
cuearr backup --config /etc/cuearr/cuearr.yaml --out /var/backups/cuearr.db
```

Stop is not required. The command logs start, finish, and duration. It does not print job rows or settings.

## Restore

Stop Cuearr first. `restore` checks `PRAGMA integrity_check`, requires a `jobs` table, then replaces `data_dir/cuearr.db`. If another process holds a write lock, the command stops and the live file is left in place.

```bash
# stop the service or container first
cuearr restore --config /etc/cuearr/cuearr.yaml --from /var/backups/cuearr.db
```

Start Cuearr again after the command finishes. Opening the database runs migrations.

## Migrations

On every open, Cuearr applies idempotent `ALTER TABLE` steps and records the result in `schema_migrations`. The current version is `3`. Version 3 adds `jobs.lidarr_command_id`, the Lidarr command Cuearr is waiting on. Version 2 added `jobs.available_at`. Earlier steps added attempt history and import status. A database written by an older binary opens on a newer one. A newer database is not rewritten down to an older binary. Take a backup before upgrading the binary or image. Opening also adds `started_at` and `finished_at` if a hand-made or truncated `jobs` table lacks them.

## Tested path

`cmd/cuearr/backup_restore_e2e_test.go` runs the documented path in CI:

1. A populated `cuearr.db` (queued, running, failed with attempt history and retry time, completed with a pending Lidarr command) plus non-default settings.
2. `cuearr backup` while the store is still open, as with a running `serve`.
3. `cuearr restore` into a fresh `data_dir`.
4. Startup steps on the restored file: open (migrations), schema version check, running-job recovery.

Every job, its attempt log, import state, Lidarr command id, and the settings must be identical after restore. The running job goes back to `queued`, as after any restart. A second test restores a backup in the first SQLite schema (no `schema_migrations`, no attempt, import, or retry columns) and checks that startup upgrades it without losing jobs.
