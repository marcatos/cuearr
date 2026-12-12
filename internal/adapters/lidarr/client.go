package lidarr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/domain"
)

const responseSnippetLimit = 4 << 10

type Client struct {
	BaseURL      string
	APIKey       string
	HTTPClient   *http.Client
	PathMap      []domain.PathMapRule
	PollInterval time.Duration
	PollTimeout  time.Duration
}

func (c Client) Ping(ctx context.Context) error {
	_, err := c.Version(ctx)
	return err
}

// Version checks the URL and API key with GET /api/v1/system/status and
// returns the Lidarr version it reports ("" when the body has none).
func (c Client) Version(ctx context.Context) (string, error) {
	body, err := c.do(ctx, http.MethodGet, "/api/v1/system/status", nil, "lidarr_ping")
	if err != nil {
		return "", err
	}
	var status struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(body, &status) != nil {
		return "", nil
	}
	return sanitizeVersion(status.Version), nil
}

// sanitizeVersion keeps a short, printable version string for the UI.
func sanitizeVersion(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 64 {
		v = v[:64]
	}
	for _, r := range v {
		if !(r == '.' || r == '-' || r == '+' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return ""
		}
	}
	return v
}

func (c Client) RequestImport(ctx context.Context, albumPath string) error {
	id, err := c.StartImport(ctx, albumPath)
	if err != nil {
		return err
	}
	return c.AwaitImport(ctx, id, c.pollTimeout())
}

func (c Client) StartImport(ctx context.Context, albumPath string) (int, error) {
	payload := struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}{
		Name: "DownloadedAlbumsScan",
		Path: domain.MapLidarrPath(albumPath, c.PathMap),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("encode Lidarr import request: %w", err)
	}
	body, err := c.do(ctx, http.MethodPost, "/api/v1/command", encoded, "lidarr_request_import")
	if err != nil {
		return 0, err
	}
	return commandID(body)
}

func (c Client) AwaitImport(ctx context.Context, id int, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = c.pollTimeout()
	}
	return c.waitForCommand(ctx, id, timeout)
}

func (c Client) do(
	ctx context.Context,
	method string,
	endpoint string,
	body []byte,
	operation string,
) ([]byte, error) {
	return c.doLimited(ctx, method, endpoint, body, operation, responseSnippetLimit)
}

func (c Client) doLimited(
	ctx context.Context,
	method string,
	endpoint string,
	body []byte,
	operation string,
	limit int64,
) ([]byte, error) {
	started := time.Now()
	slog.Info("Lidarr request started", "operation", operation)

	request, err := http.NewRequestWithContext(
		ctx,
		method,
		strings.TrimRight(c.BaseURL, "/")+endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		slog.Error("Lidarr request failed",
			"operation", operation,
			"duration_ms", time.Since(started).Milliseconds(),
			"error_type", "build_request",
		)
		return nil, fmt.Errorf("build Lidarr request: %w", err)
	}
	request.Header.Set("X-Api-Key", c.APIKey)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := c.httpClient().Do(request)
	if err != nil {
		slog.Error("Lidarr request failed",
			"operation", operation,
			"duration_ms", time.Since(started).Milliseconds(),
			"error_type", "transport",
		)
		return nil, fmt.Errorf("send Lidarr request: %w", err)
	}
	defer response.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(response.Body, limit))
	if readErr != nil {
		slog.Error("Lidarr request failed",
			"operation", operation,
			"duration_ms", time.Since(started).Milliseconds(),
			"status", response.StatusCode,
			"error_type", "read_response",
		)
		return nil, fmt.Errorf("Lidarr returned HTTP %d; read response: %w", response.StatusCode, readErr)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		slog.Warn("Lidarr request rejected",
			"operation", operation,
			"duration_ms", time.Since(started).Milliseconds(),
			"status", response.StatusCode,
		)
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > responseSnippetLimit {
			snippet = snippet[:responseSnippetLimit]
		}
		return nil, statusError{code: response.StatusCode, body: c.sanitize(snippet)}
	}

	slog.Info("Lidarr request completed",
		"operation", operation,
		"duration_ms", time.Since(started).Milliseconds(),
		"status", response.StatusCode,
	)
	return body, nil
}

func (c Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

type statusError struct {
	code int
	body string
}

func (e statusError) Error() string {
	return fmt.Sprintf("Lidarr returned HTTP %d: %s", e.code, e.body)
}

func (c Client) sanitize(value string) string {
	if c.APIKey == "" {
		return value
	}
	return strings.ReplaceAll(value, c.APIKey, "[REDACTED]")
}
