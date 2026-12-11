package domain

import "time"

const (
	JobQueued     = "queued"
	JobRunning    = "running"
	JobPublishing = "publishing"
	JobCompleted  = "completed"
	JobFailed     = "failed"

	ImportNone      = "none"
	ImportRequested = "requested"
	ImportImported  = "imported"
	ImportFailed    = "failed"
	ImportSkipped   = "skipped"
)

type JobAttempt struct {
	Number int       `json:"n"`
	At     time.Time `json:"at"`
	Error  string    `json:"error"`
}

type Job struct {
	ID, Fingerprint, CuePath, ImagePath, OutDir, Status, Engine, Log, Error string
	ImportStatus, ImportError                                               string
	CreatedAt, StartedAt, FinishedAt, ImportRequestedAt, ImportFinishedAt   time.Time
	// AvailableAt is the earliest time an automatic retry may be claimed.
	// Zero means the job is eligible immediately.
	AvailableAt time.Time
	// LidarrCommandID is the DownloadedAlbumsScan command for an in-flight import.
	// Zero means the id was not saved.
	LidarrCommandID int
	AttemptCount    int
	AttemptLog      []JobAttempt
}
