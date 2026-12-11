package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type importCommander interface {
	StartImport(ctx context.Context, albumPath string) (int, error)
	AwaitImport(ctx context.Context, commandID int, timeout time.Duration) error
}

type importCommandStore interface {
	SaveImportCommand(ctx context.Context, id string, commandID int, requestedAt time.Time) error
	ListRequestedImports(ctx context.Context, limit int) ([]domain.Job, error)
}

func (s ImportService) requestAndWait(
	ctx context.Context,
	imports ports.ImportStore,
	requested *domain.Job,
	settings domain.Settings,
) error {
	commander, commandOK := s.Client.(importCommander)
	saver, saveOK := imports.(importCommandStore)
	if s.Client == nil || !commandOK || !saveOK {
		return s.Client.RequestImport(ctx, requested.OutDir)
	}
	id, err := commander.StartImport(ctx, requested.OutDir)
	if err != nil {
		return err
	}
	requested.LidarrCommandID = id
	if err := saver.SaveImportCommand(ctx, requested.ID, id, requested.ImportRequestedAt); err != nil {
		return fmt.Errorf("save Lidarr command %d: %w", id, err)
	}
	s.logger().Info("lidarr command saved", "job_id", requested.ID, "command_id", id)
	return commander.AwaitImport(ctx, id, settings.CommandTimeout())
}

// ResumeRequestedImports continues Lidarr commands that were still requested
// when the process stopped. A missing, gone, or expired command is marked failed
// so the job can be imported again.
func (s ImportService) ResumeRequestedImports(
	ctx context.Context,
	settings domain.Settings,
) (n int, resultErr error) {
	started := time.Now()
	log := s.logger()
	log.Info("lidarr import resume started")
	defer func() {
		log.Info("lidarr import resume finished",
			"processed", n,
			"duration_ms", time.Since(started).Milliseconds(),
			"ok", resultErr == nil,
		)
	}()
	lister, ok := s.Store.(importCommandStore)
	if !ok {
		log.Warn("lidarr import resume skipped", "reason", "store has no command id")
		return 0, nil
	}
	jobs, err := lister.ListRequestedImports(ctx, pendingImportListLimit)
	if err != nil {
		return 0, err
	}
	var failures []error
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		n++
		if err := s.resumeOne(ctx, job, settings); err != nil {
			failures = append(failures, err)
		}
	}
	return n, errors.Join(failures...)
}

func (s ImportService) resumeOne(ctx context.Context, job domain.Job, settings domain.Settings) error {
	timeout := settings.CommandTimeout()
	deadline := job.ImportRequestedAt.Add(timeout)
	requestErr := s.resumeWait(ctx, job, deadline, timeout)
	if requestErr != nil && ctx.Err() != nil {
		s.logger().Warn("lidarr import resume interrupted",
			"job_id", job.ID,
			"command_id", job.LidarrCommandID,
			"error", requestErr.Error(),
		)
		return nil
	}
	now := s.now()
	result := domain.CompleteImportOK(job, now)
	if requestErr != nil {
		result = domain.CompleteImportFail(job, now, requestErr.Error())
		s.logger().Warn("lidarr import resume failed",
			"job_id", job.ID,
			"command_id", job.LidarrCommandID,
			"error", requestErr.Error(),
		)
	} else {
		s.logger().Info("lidarr import resume completed", "job_id", job.ID, "command_id", job.LidarrCommandID)
	}
	imports, ok := s.Store.(ports.ImportStore)
	if !ok {
		return errors.New("store does not support atomic imports")
	}
	if err := imports.FinishImport(ctx, result); err != nil {
		return fmt.Errorf("job %s: persist resume: %w", job.ID, err)
	}
	return nil
}

func (s ImportService) resumeWait(ctx context.Context, job domain.Job, deadline time.Time, timeout time.Duration) error {
	if job.LidarrCommandID <= 0 {
		return errors.New("Lidarr command id was not saved before Cuearr restarted; request the import again")
	}
	if !s.now().Before(deadline) {
		return fmt.Errorf("Lidarr command %d is older than the %s command timeout; request the import again", job.LidarrCommandID, timeout)
	}
	commander, ok := s.Client.(importCommander)
	if s.Client == nil || !ok {
		return errors.New("Lidarr client cannot resume a command; request the import again")
	}
	remaining := deadline.Sub(s.now())
	s.logger().Info("lidarr command resume",
		"job_id", job.ID,
		"command_id", job.LidarrCommandID,
		"remaining", remaining.String(),
	)
	err := commander.AwaitImport(ctx, job.LidarrCommandID, remaining)
	if errors.Is(err, ports.ErrLidarrCommandGone) {
		return fmt.Errorf("Lidarr command %d is gone; request the import again", job.LidarrCommandID)
	}
	return err
}
