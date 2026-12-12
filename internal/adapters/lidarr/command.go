package lidarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

const (
	defaultPollInterval = time.Second
	defaultPollTimeout  = 2 * time.Minute
)

type commandState struct {
	ID      int    `json:"id"`
	Status  string `json:"status"`
	Result  string `json:"result"`
	Message string `json:"message"`
}

func commandID(body []byte) (int, error) {
	var state commandState
	if err := json.Unmarshal(body, &state); err != nil {
		return 0, fmt.Errorf("decode Lidarr command: %w", err)
	}
	if state.ID <= 0 {
		return 0, fmt.Errorf("Lidarr command response did not include an id")
	}
	return state.ID, nil
}

func (c Client) waitForCommand(ctx context.Context, id int, timeout time.Duration) error {
	interval := c.pollInterval()
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	started := time.Now()
	slog.Info("Lidarr command poll started", "command_id", id, "timeout", timeout.String())

	for {
		body, err := c.do(waitCtx, http.MethodGet, fmt.Sprintf("/api/v1/command/%d", id), nil, "lidarr_command_poll")
		if err != nil && ctx.Err() == nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			// The wait budget ran out while a poll was in flight: that is the
			// same timeout as running out between polls, not a Lidarr failure.
			slog.Warn("Lidarr command poll timed out",
				"command_id", id,
				"duration_ms", time.Since(started).Milliseconds(),
			)
			return fmt.Errorf("lidarr command %d timed out after %s", id, timeout)
		}
		if err != nil {
			slog.Error("Lidarr command poll failed",
				"command_id", id,
				"duration_ms", time.Since(started).Milliseconds(),
				"error", err.Error(),
			)
			var status statusError
			if errors.As(err, &status) && status.code == http.StatusNotFound {
				return fmt.Errorf("lidarr command %d is gone: %w", id, ports.ErrLidarrCommandGone)
			}
			return err
		}
		var state commandState
		if err := json.Unmarshal(body, &state); err != nil {
			return fmt.Errorf("decode Lidarr command %d: %w", id, err)
		}
		if terminalCommand(state.Status) {
			if err := commandOutcome(id, state); err != nil {
				slog.Warn("Lidarr command finished unsuccessfully",
					"command_id", id,
					"status", state.Status,
					"result", state.Result,
					"duration_ms", time.Since(started).Milliseconds(),
				)
				return err
			}
			slog.Info("Lidarr command finished",
				"command_id", id,
				"result", state.Result,
				"duration_ms", time.Since(started).Milliseconds(),
			)
			return nil
		}
		timer := time.NewTimer(interval)
		select {
		case <-waitCtx.Done():
			timer.Stop()
			slog.Warn("Lidarr command poll timed out",
				"command_id", id,
				"duration_ms", time.Since(started).Milliseconds(),
			)
			return fmt.Errorf("lidarr command %d timed out after %s", id, timeout)
		case <-timer.C:
		}
	}
}

func (c Client) pollInterval() time.Duration {
	if c.PollInterval > 0 {
		return c.PollInterval
	}
	return defaultPollInterval
}

func (c Client) pollTimeout() time.Duration {
	if c.PollTimeout > 0 {
		return c.PollTimeout
	}
	return defaultPollTimeout
}

func terminalCommand(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "failed", "aborted":
		return true
	default:
		return false
	}
}

func commandOutcome(id int, state commandState) error {
	status := strings.ToLower(strings.TrimSpace(state.Status))
	result := strings.ToLower(strings.TrimSpace(state.Result))
	if status == "completed" && (result == "" || result == "successful" || result == "success") {
		return nil
	}
	message := strings.TrimSpace(state.Message)
	if message == "" {
		message = "Lidarr reported " + status
		if result != "" {
			message += " (" + result + ")"
		}
	}
	return fmt.Errorf("lidarr command %d %s: %s", id, resultOrStatus(result, status), message)
}

func resultOrStatus(result, status string) string {
	if result != "" {
		return result
	}
	return status
}
