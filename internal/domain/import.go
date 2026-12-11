package domain

import (
	"fmt"
	"time"
)

const ImportRequestCooldown = 2 * time.Minute

func BeginImportRequest(job Job, now time.Time) (Job, error) {
	return BeginImportRequestWithin(job, now, ImportRequestCooldown)
}

// BeginImportRequestWithin is BeginImportRequest with an explicit cooldown.
// A non-positive cooldown uses ImportRequestCooldown. The cooldown should be at
// least as long as the Lidarr command wait, so a second scan is not started
// while the first command is still running.
func BeginImportRequestWithin(job Job, now time.Time, cooldown time.Duration) (Job, error) {
	if cooldown <= 0 {
		cooldown = ImportRequestCooldown
	}
	status := job.ImportStatus
	if status == "" {
		status = ImportNone
	}

	switch status {
	case ImportNone, ImportFailed, ImportSkipped:
	case ImportRequested:
		if now.Before(job.ImportRequestedAt.Add(cooldown)) {
			return job, fmt.Errorf("import request is within %s cooldown", cooldown)
		}
	case ImportImported:
		return job, fmt.Errorf("import already completed")
	default:
		return job, fmt.Errorf("cannot request import from status %q", status)
	}

	job.ImportStatus = ImportRequested
	job.ImportError = ""
	job.ImportRequestedAt = now
	job.ImportFinishedAt = time.Time{}
	job.LidarrCommandID = 0
	return job, nil
}

func CompleteImportOK(job Job, now time.Time) Job {
	job.ImportStatus = ImportImported
	job.ImportError = ""
	job.ImportFinishedAt = now
	return job
}

func CompleteImportFail(job Job, now time.Time, errMsg string) Job {
	job.ImportStatus = ImportFailed
	job.ImportError = errMsg
	job.ImportFinishedAt = now
	return job
}

func SkipImport(job Job, reason string) Job {
	job.ImportStatus = ImportSkipped
	job.ImportError = reason
	return job
}
