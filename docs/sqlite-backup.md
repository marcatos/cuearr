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

On every open, Cuearr applies idempotent `ALTER TABLE` steps and records the result in `schema_migrations`. The current version is `3`. Version 3 adds `jobs.lidarr_command_id`, the Lidarr command Cuearr is waiting on. Version 2 added `jobs.available_at`. Earlier steps added attempt history and import status. A database written by an older binary opens on a newer one. A newer database is not rewritten down to an older binary. Take a backup before upgrading the binary or image.
