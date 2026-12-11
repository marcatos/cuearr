package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

// Webhook posts job notices as JSON. It retries network errors and HTTP 5xx.
type Webhook struct {
	Client   *http.Client
	Attempts int
	Backoff  time.Duration
	Log      *slog.Logger
}

func (w Webhook) Notify(ctx context.Context, rawURL string, notice ports.JobNotice) error {
	body, err := json.Marshal(notice)
	if err != nil {
		return fmt.Errorf("encode webhook: %w", err)
	}
	attempts := w.Attempts
	if attempts < 1 {
		attempts = 3
	}
	backoff := w.Backoff
	if backoff <= 0 {
		backoff = 100 * time.Millisecond
	}
	var last error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := w.client().Do(req)
		if err != nil {
			last = err
			w.log().Warn("webhook attempt failed", "attempt", attempt, "event", notice.Event, "job_id", notice.JobID, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		} else {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode < 500 {
				if resp.StatusCode >= 300 {
					return fmt.Errorf("webhook status %d", resp.StatusCode)
				}
				w.log().Info("webhook delivered", "event", notice.Event, "job_id", notice.JobID, "attempt", attempt, "duration_ms", time.Since(start).Milliseconds())
				return nil
			}
			last = fmt.Errorf("webhook status %d", resp.StatusCode)
			w.log().Warn("webhook attempt failed", "attempt", attempt, "event", notice.Event, "job_id", notice.JobID, "status", resp.StatusCode, "duration_ms", time.Since(start).Milliseconds())
		}
		if attempt == attempts {
			break
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		backoff *= 2
	}
	return last
}

func (w Webhook) client() *http.Client {
	if w.Client != nil {
		return w.Client
	}
	return http.DefaultClient
}

func (w Webhook) log() *slog.Logger {
	if w.Log != nil {
		return w.Log
	}
	return slog.Default()
}
