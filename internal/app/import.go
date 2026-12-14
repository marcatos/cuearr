package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

const pendingImportListLimit = 1000

type ImportService struct {
	Store  ports.JobStore
	Client ports.LidarrClient
	Clock  func() time.Time
	Log    *slog.Logger
}

// AfterSplitComplete updates import fields for a completed job using settings.
func (s ImportService) AfterSplitComplete(
	ctx context.Context,
	job domain.Job,
	settings domain.Settings,
) (domain.Job, error) {
	return s.afterSplit(ctx, job, settings, false)
}

// afterSplit requests the Lidarr import of a completed job. With manual unset,
// a disc of a grouped box set whose album folder still lacks other discs is
// skipped instead: Lidarr rejects a partial album ("Has missing tracks"), and
// the last disc to publish asks for the whole folder. A manual request always
// goes to Lidarr.
func (s ImportService) afterSplit(
	ctx context.Context,
	job domain.Job,
	settings domain.Settings,
	manual bool,
) (result domain.Job, resultErr error) {
	start := time.Now()
	log := s.logger()
	log.Info("post-split import start", "job_id", job.ID, "import_status", job.ImportStatus)
	defer func() {
		log.Info("post-split import finished",
			"job_id", job.ID,
			"import_status", result.ImportStatus,
			"total_ms", time.Since(start).Milliseconds(),
			"ok", resultErr == nil,
		)
	}()

	if job.Status != domain.JobCompleted {
		return job, fmt.Errorf("job %q is not completed", job.ID)
	}

	if settings.InPlace {
		return s.skipIfPending(ctx, job, "in-place output")
	}
	if !settings.LidarrImportEnabled || s.Client == nil ||
		strings.TrimSpace(settings.LidarrURL) == "" ||
		strings.TrimSpace(settings.LidarrAPIKey) == "" {
		return s.skipIfPending(ctx, job, "Lidarr import disabled or not configured")
	}

	group := readDiscGroup(job.OutDir)
	if !manual {
		if missing := group.missing(); len(missing) > 0 {
			return s.skipIfPending(ctx, job, fmt.Sprintf(
				"waiting for disc %s of %d: Lidarr rejects a partial album, so the import is requested when the last disc is published",
				joinInts(missing), group.total))
		}
	}

	now := s.now()
	imports, ok := s.Store.(ports.ImportStore)
	if !ok {
		return job, errors.New("store does not support atomic imports")
	}
	requested, err := imports.ClaimImport(ctx, job.ID, now, settings.CommandTimeout())
	if err != nil {
		return job, err
	}

	requestErr := s.requestAndWait(ctx, imports, &requested, settings)
	if requestErr != nil {
		result = domain.CompleteImportFail(requested, now, requestErr.Error())
	} else {
		result = domain.CompleteImportOK(requested, now)
	}
	if err := imports.FinishImport(ctx, result); err != nil {
		return result, errors.Join(requestErr, fmt.Errorf("persist import result: %w", err))
	}
	if requestErr != nil {
		log.Warn("Lidarr import request failed",
			"job_id", job.ID,
			"output_dir", job.OutDir,
			"error", requestErr.Error(),
		)
		return result, requestErr
	}
	log.Info("Lidarr import request completed", "job_id", job.ID, "output_dir", job.OutDir)
	s.markSiblingDiscsImported(ctx, result, group, now)
	return result, nil
}

// discGroup is what a grouped album folder's manifest says about its discs,
// read before Lidarr moves the folder away.
type discGroup struct {
	total int
	jobs  map[int]string // disc -> job that published it
}

func readDiscGroup(outDir string) discGroup {
	if strings.TrimSpace(outDir) == "" {
		return discGroup{}
	}
	manifest, ok := readPublication(outDir)
	if !ok || manifest.DiscTotal < 2 {
		return discGroup{}
	}
	group := discGroup{total: manifest.DiscTotal, jobs: map[int]string{}}
	for _, disc := range manifestDiscs(manifest) {
		if disc.Disc >= 1 && len(disc.Files) > 0 {
			group.jobs[disc.Disc] = disc.JobID
		}
	}
	return group
}

// missing lists the discs of a grouped box set that the album folder does not
// hold yet. It is empty for anything that is not a known multi-disc group.
func (g discGroup) missing() []int {
	if g.total < 2 || len(g.jobs) == 0 {
		return nil
	}
	var out []int
	for disc := 1; disc <= g.total; disc++ {
		if _, ok := g.jobs[disc]; !ok {
			out = append(out, disc)
		}
	}
	return out
}

// markSiblingDiscsImported records that Lidarr imported the other discs of the
// box set together with this job's folder, so their jobs do not keep showing a
// skipped or failed import for tracks Lidarr already has.
func (s ImportService) markSiblingDiscsImported(ctx context.Context, imported domain.Job, group discGroup, now time.Time) {
	if len(group.jobs) < 2 || len(group.missing()) > 0 {
		return
	}
	for disc, id := range group.jobs {
		if id == "" || id == imported.ID {
			continue
		}
		sibling, err := s.Store.Get(ctx, id)
		if err != nil {
			s.logger().Warn("sibling disc job lookup failed", "job_id", id, "disc", disc, "error", err.Error())
			continue
		}
		if sibling.Status != domain.JobCompleted || sibling.OutDir != imported.OutDir {
			continue
		}
		if sibling.ImportStatus != domain.ImportNone && sibling.ImportStatus != "" &&
			sibling.ImportStatus != domain.ImportSkipped && sibling.ImportStatus != domain.ImportFailed {
			continue
		}
		done := domain.CompleteImportOK(sibling, now)
		if err := s.Store.Update(ctx, done); err != nil {
			s.logger().Warn("sibling disc import state not saved", "job_id", id, "disc", disc, "error", err.Error())
			continue
		}
		s.logger().Info("sibling disc imported with album folder",
			"job_id", id, "disc", disc, "imported_by", imported.ID, "output_dir", imported.OutDir)
	}
}

func joinInts(values []int) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ", ")
}

// RequestImportForJob is the manual/API path for completed jobs.
func (s ImportService) RequestImportForJob(
	ctx context.Context,
	jobID string,
	settings domain.Settings,
) (domain.Job, error) {
	return s.requestImportForJob(ctx, jobID, settings, true)
}

func (s ImportService) requestImportForJob(
	ctx context.Context,
	jobID string,
	settings domain.Settings,
	manual bool,
) (domain.Job, error) {
	start := time.Now()
	s.logger().Info("import request start", "job_id", jobID, "manual", manual)
	job, err := s.Store.Get(ctx, jobID)
	if err != nil {
		s.logger().Error("import request lookup failed",
			"job_id", jobID,
			"total_ms", time.Since(start).Milliseconds(),
			"error", err.Error(),
		)
		return domain.Job{}, err
	}
	result, err := s.afterSplit(ctx, job, settings, manual)
	s.logger().Info("import request finished",
		"job_id", jobID,
		"manual", manual,
		"import_status", result.ImportStatus,
		"total_ms", time.Since(start).Milliseconds(),
		"ok", err == nil,
	)
	return result, err
}

// PollPendingImports retries completed imports when the safety-net poller is enabled.
func (s ImportService) PollPendingImports(
	ctx context.Context,
	settings domain.Settings,
) (n int, resultErr error) {
	if settings.LidarrPollIntervalSec <= 0 {
		return 0, nil
	}

	start := time.Now()
	log := s.logger()
	log.Info("pending import poll start", "list_limit", pendingImportListLimit)
	defer func() {
		log.Info("pending import poll finished",
			"processed", n,
			"total_ms", time.Since(start).Milliseconds(),
			"ok", resultErr == nil,
		)
	}()

	lister, ok := s.Store.(ports.PendingImportLister)
	if !ok {
		return 0, errors.New("store does not support pending import queries")
	}
	staleBefore := s.now().Add(-settings.CommandTimeout())
	var requestErrors []error
	afterID := ""
	for {
		jobs, err := lister.ListPendingImports(ctx, staleBefore, afterID, pendingImportListLimit)
		if err != nil {
			return n, errors.Join(append(requestErrors, err)...)
		}
		for _, job := range jobs {
			staleRequest := job.ImportStatus == domain.ImportRequested &&
				!s.now().Before(job.ImportRequestedAt.Add(settings.CommandTimeout()))
			if job.Status != domain.JobCompleted || (!importPending(job.ImportStatus) && !staleRequest) {
				continue
			}
			n++
			if _, err := s.requestImportForJob(ctx, job.ID, settings, false); err != nil && !errors.Is(err, domain.ErrConflict) {
				requestErrors = append(requestErrors, fmt.Errorf("job %s: %w", job.ID, err))
			}
		}
		if len(jobs) < pendingImportListLimit {
			break
		}
		afterID = jobs[len(jobs)-1].ID
	}
	return n, errors.Join(requestErrors...)
}

func (s ImportService) skipIfPending(
	ctx context.Context,
	job domain.Job,
	reason string,
) (domain.Job, error) {
	if !importPending(job.ImportStatus) || job.ImportStatus == domain.ImportFailed {
		return job, nil
	}
	skipped := domain.SkipImport(job, reason)
	if err := s.Store.Update(ctx, skipped); err != nil {
		return skipped, fmt.Errorf("persist skipped import: %w", err)
	}
	s.logger().Info("Lidarr import skipped", "job_id", job.ID, "reason", reason)
	return skipped, nil
}

func (s ImportService) now() time.Time {
	if s.Clock != nil {
		return s.Clock().UTC()
	}
	return time.Now().UTC()
}

func (s ImportService) logger() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func importPending(status string) bool {
	return status == "" || status == domain.ImportNone || status == domain.ImportFailed
}
