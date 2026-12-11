-- cuearr SQLite fixture: the schema a fresh install of v0.10.2, v0.10.3, v0.10.4, v0.11.0 created,
-- populated with jobs in every state that release knew about.
-- Reconstructed from internal/adapters/store/sqlite/migrate.go at the tag(s);
-- used by upgrade_matrix_test.go (#39). Secrets are placeholders.

CREATE TABLE jobs (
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

CREATE INDEX idx_jobs_created_at ON jobs(created_at DESC);
CREATE INDEX idx_jobs_pending_import ON jobs(status, import_status, id);

CREATE TABLE settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	payload TEXT NOT NULL DEFAULT '{}'
);

CREATE TABLE schema_migrations (
	version INTEGER PRIMARY KEY,
	applied_at TEXT NOT NULL
);
INSERT INTO schema_migrations (version, applied_at) VALUES (1, '2026-06-01T00:00:00Z');
INSERT INTO schema_migrations (version, applied_at) VALUES (2, '2026-07-01T00:00:00Z');
INSERT INTO schema_migrations (version, applied_at) VALUES (3, '2026-08-01T00:00:00Z');

INSERT INTO jobs (id, fingerprint, cue_path, image_path, status, created_at, available_at) VALUES ('job-01-queued', 'fp-01-queued', '/watch/job-01-queued/album.cue', '/watch/job-01-queued/album.flac', 'queued', '2026-09-11T11:00:00Z', '2026-09-11T11:00:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, status, error_text, attempt_count, attempt_log, created_at, available_at) VALUES ('job-02-queued-retry', 'fp-02-queued-retry', '/watch/job-02-queued-retry/album.cue', '/watch/job-02-queued-retry/album.flac', 'queued', '', 1, '[{"n":1,"at":"2026-09-11T11:06:00Z","error":"shntool: exit status 1"}]', '2026-09-11T11:05:00Z', '2026-09-11T11:10:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, status, log_text, attempt_count, created_at, started_at) VALUES ('job-03-running', 'fp-03-running', '/watch/job-03-running/album.cue', '/watch/job-03-running/album.flac', 'running', 'splitting', 1, '2026-09-12T12:00:00Z', '2026-09-12T12:01:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, attempt_count, created_at, started_at) VALUES ('job-04-publishing', 'fp-04-publishing', '/watch/job-04-publishing/album.cue', '/watch/job-04-publishing/album.flac', '/out/Artist Four - Album (2001)', 'publishing', 'shntool', 1, '2026-09-13T13:00:00Z', '2026-09-13T13:01:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, log_text, import_status, attempt_count, created_at, started_at, finished_at) VALUES ('job-05-completed', 'fp-05-completed', '/watch/job-05-completed/album.cue', '/watch/job-05-completed/album.flac', '/out/Artist Five - Album (2005)', 'completed', 'shntool', 'output files:
- 01 - One.flac
- 02 - Two.flac', 'none', 1, '2026-09-14T14:00:00Z', '2026-09-14T14:01:00Z', '2026-09-14T14:03:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, import_status, import_requested_at, attempt_count, created_at, started_at, finished_at, lidarr_command_id) VALUES ('job-06-import-requested', 'fp-06-import-requested', '/watch/job-06-import-requested/album.cue', '/watch/job-06-import-requested/album.flac', '/out/Artist Six - Ünïcödé (1999)', 'completed', 'shntool', 'requested', '2026-09-15T15:03:00Z', 1, '2026-09-15T15:00:00Z', '2026-09-15T15:01:00Z', '2026-09-15T15:02:00Z', 4242);
INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, import_status, import_requested_at, import_finished_at, attempt_count, attempt_log, created_at, started_at, finished_at) VALUES ('job-07-imported', 'fp-07-imported', '/watch/job-07-imported/album.cue', '/watch/job-07-imported/album.flac', '/out/Artist Seven - It''s Live (2010)', 'completed', 'shntool', 'imported', '2026-09-16T16:03:00Z', '2026-09-16T16:04:00Z', 2, '[{"n":1,"at":"2026-09-16T16:01:00Z","error":"disk full"}]', '2026-09-16T16:00:00Z', '2026-09-16T16:01:00Z', '2026-09-16T16:02:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, import_status, import_error, import_requested_at, import_finished_at, attempt_count, created_at, started_at, finished_at) VALUES ('job-08-import-failed', 'fp-08-import-failed', '/watch/job-08-import-failed/album.cue', '/watch/job-08-import-failed/album.flac', '/out/Artist Eight - Album (2018)', 'completed', 'shntool', 'failed', 'lidarr: 503 Service Unavailable', '2026-09-17T17:03:00Z', '2026-09-17T17:04:00Z', 1, '2026-09-17T17:00:00Z', '2026-09-17T17:01:00Z', '2026-09-17T17:02:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, out_dir, status, engine, import_status, attempt_count, created_at, started_at, finished_at) VALUES ('job-09-import-skipped', 'fp-09-import-skipped', '/watch/job-09-import-skipped/album.cue', '/watch/job-09-import-skipped/album.flac', '/out/Artist Nine - Album (2019)', 'completed', 'native', 'skipped', 1, '2026-09-18T18:00:00Z', '2026-09-18T18:01:00Z', '2026-09-18T18:02:00Z');
INSERT INTO jobs (id, fingerprint, cue_path, image_path, status, engine, error_text, attempt_count, attempt_log, created_at, started_at, finished_at, available_at) VALUES ('job-10-failed', 'fp-10-failed', '/watch/job-10-failed/album.cue', '/watch/job-10-failed/album.flac', 'failed', 'shntool', 'flac: decode error', 3, '[{"n":1,"at":"2026-09-19T19:00:00Z","error":"first"},{"n":2,"at":"2026-09-19T19:01:00Z","error":"second"},{"n":3,"at":"2026-09-19T19:02:00Z","error":"flac: decode error"}]', '2026-09-19T19:00:00Z', '2026-09-19T19:01:00Z', '2026-09-19T19:02:00Z', '2026-09-19T19:03:00Z');

INSERT INTO settings (id, payload) VALUES (1, '{"WatchDirs":["/watch"],"OutDir":"/out","InPlace":false,"Engine":"shntool","LidarrURL":"http://lidarr.test:8686","LidarrAPIKey":"fixture-lidarr-key","LidarrImportEnabled":true,"LidarrPathMap":[{"from":"/out","to":"/music/in"}],"LidarrPollIntervalSec":30,"LidarrCommandTimeoutSec":900,"MaxRetries":4,"RetryBackoffSec":60,"Pregap":"keep","MinFreeMB":512,"MetricsEnabled":true,"WebhookURL":"http://hooks.example.test/cuearr","PlexRefreshEnabled":true,"PlexURL":"http://plex.test:32400","PlexToken":"fixture-plex-token","PlexSection":"3","PlexPathFrom":"/out","PlexPathTo":"/data/music","Auth":{"password_hash":"fixture-not-a-real-hash"}}');
