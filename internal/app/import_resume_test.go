package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type resumeStore struct {
	*fakeJobStore
}

func (s *resumeStore) SaveImportCommand(ctx context.Context, id string, commandID int, requestedAt time.Time) error {
	job, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if job.ImportStatus != domain.ImportRequested || !job.ImportRequestedAt.Equal(requestedAt) {
		return domain.ErrConflict
	}
	job.LidarrCommandID = commandID
	return s.Update(ctx, job)
}

func (s *resumeStore) ListRequestedImports(ctx context.Context, _ int) ([]domain.Job, error) {
	jobs, err := s.List(ctx, 0)
	if err != nil {
		return nil, err
	}
	var out []domain.Job
	for _, job := range jobs {
		if job.Status == domain.JobCompleted && job.ImportStatus == domain.ImportRequested {
			out = append(out, job)
		}
	}
	return out, nil
}

type resumeClient struct {
	id      int
	awaited []int
	results map[int]error
	onAwait func(id int) error
}

func (c *resumeClient) Ping(context.Context) error { return nil }

func (c *resumeClient) RequestImport(context.Context, string) error {
	return errors.New("RequestImport should not run when the command id can be saved")
}

func (c *resumeClient) StartImport(context.Context, string) (int, error) {
	return c.id, nil
}

func (c *resumeClient) AwaitImport(_ context.Context, id int, _ time.Duration) error {
	c.awaited = append(c.awaited, id)
	if c.onAwait != nil {
		return c.onAwait(id)
	}
	if c.results == nil {
		return nil
	}
	return c.results[id]
}

func TestAfterSplitComplete_SavesCommandBeforeWaiting(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	job := completedImportJob("persist-command", domain.ImportNone)
	store := &resumeStore{fakeJobStore: newImportStore(t, job)}
	client := &resumeClient{id: 15}
	client.onAwait = func(id int) error {
		got, err := store.Get(ctx, job.ID)
		if err != nil {
			return err
		}
		if got.LidarrCommandID != id || got.ImportStatus != domain.ImportRequested {
			return errors.New("command id was not saved before the wait")
		}
		return nil
	}
	service := app.ImportService{Store: store, Client: client, Clock: func() time.Time { return now }}
	got, err := service.AfterSplitComplete(ctx, job, enabledImportSettings())
	if err != nil {
		t.Fatal(err)
	}
	if got.ImportStatus != domain.ImportImported || got.LidarrCommandID != 15 {
		t.Fatalf("status=%s command=%d", got.ImportStatus, got.LidarrCommandID)
	}
}

func TestResumeRequestedImports_RestartsOrFailsAfterRestart(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)
	live := completedImportJob("live", domain.ImportRequested)
	live.ImportRequestedAt = now.Add(-time.Minute)
	live.LidarrCommandID = 42
	lost := completedImportJob("lost", domain.ImportRequested)
	lost.ImportRequestedAt = now.Add(-time.Minute)
	expired := completedImportJob("expired", domain.ImportRequested)
	expired.ImportRequestedAt = now.Add(-11 * time.Minute)
	expired.LidarrCommandID = 7
	gone := completedImportJob("gone", domain.ImportRequested)
	gone.ImportRequestedAt = now.Add(-time.Minute)
	gone.LidarrCommandID = 9
	store := &resumeStore{fakeJobStore: newImportStore(t, live, lost, expired, gone)}
	client := &resumeClient{results: map[int]error{
		42: nil,
		9:  ports.ErrLidarrCommandGone,
	}}
	service := app.ImportService{Store: store, Client: client, Clock: func() time.Time { return now }}
	settings := enabledImportSettings()
	settings.LidarrCommandTimeoutSec = 600
	n, err := service.ResumeRequestedImports(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("processed=%d", n)
	}
	seen := map[int]bool{}
	for _, id := range client.awaited {
		seen[id] = true
	}
	if len(client.awaited) != 2 || !seen[42] || !seen[9] {
		t.Fatalf("awaited=%v", client.awaited)
	}
	assertImport(t, store, "live", domain.ImportImported, "")
	assertImport(t, store, "lost", domain.ImportFailed, "command id was not saved")
	assertImport(t, store, "expired", domain.ImportFailed, "older than")
	assertImport(t, store, "gone", domain.ImportFailed, "is gone")
	failed, err := store.Get(ctx, "lost")
	if err != nil {
		t.Fatal(err)
	}
	again, err := domain.BeginImportRequest(failed, now.Add(time.Minute))
	if err != nil || again.ImportStatus != domain.ImportRequested || again.LidarrCommandID != 0 {
		t.Fatalf("reimport status=%s command=%d err=%v", again.ImportStatus, again.LidarrCommandID, err)
	}
}

func assertImport(t *testing.T, store *resumeStore, id, status, snippet string) {
	t.Helper()
	job, err := store.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if job.ImportStatus != status || !strings.Contains(job.ImportError, snippet) {
		t.Fatalf("%s status=%s error=%q", id, job.ImportStatus, job.ImportError)
	}
}
