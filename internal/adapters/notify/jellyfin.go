package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Jellyfin tells one Jellyfin server about a new album folder. With a path it
// POSTs /Library/Media/Updated; when that endpoint is missing (404/405) or no
// path is given it falls back to a full POST /Library/Refresh.
type Jellyfin struct {
	Client *http.Client
	Log    *slog.Logger
}

func (j Jellyfin) RefreshPath(ctx context.Context, baseURL, apiKey, path string) error {
	start := time.Now()
	if err := ValidateServerURL(baseURL); err != nil {
		return errors.New("jellyfin url: " + err.Error())
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	mode := "path"
	err := errors.New("no request sent")
	if strings.TrimSpace(path) != "" {
		err = withRetry(ctx, func() error { return j.mediaUpdated(ctx, base, apiKey, path) })
	}
	if strings.TrimSpace(path) == "" || isNotSupported(err) {
		mode = "library"
		err = withRetry(ctx, func() error { return j.post(ctx, base+"/Library/Refresh", apiKey, nil) })
	}
	if err != nil {
		j.log().Error("jellyfin refresh failed", "mode", mode, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	j.log().Info("jellyfin refresh requested", "mode", mode, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

// Ping checks the URL and API key with one authenticated GET /System/Info.
// It never retries and returns the server name and version on success.
func (j Jellyfin) Ping(ctx context.Context, baseURL, apiKey string) (string, error) {
	if err := ValidateServerURL(baseURL); err != nil {
		return "", errors.New("jellyfin url: " + err.Error())
	}
	if strings.TrimSpace(apiKey) == "" {
		return "", errors.New("jellyfin api key is required")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/System/Info", nil)
	if err != nil {
		return "", errors.New("jellyfin: build request")
	}
	req.Header.Set("X-Emby-Token", apiKey)
	req.Header.Set("Accept", "application/json")
	body, err := doRequest(j.Client, req, "jellyfin")
	if err != nil {
		return "", unwrapPermanent(err)
	}
	var info struct {
		ServerName string `json:"ServerName"`
		Version    string `json:"Version"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return "", errors.New("jellyfin: response is not Jellyfin system info JSON")
	}
	return strings.TrimSpace(info.ServerName + " " + info.Version), nil
}

func (j Jellyfin) mediaUpdated(ctx context.Context, base, apiKey, path string) error {
	payload, err := json.Marshal(map[string]any{
		"Updates": []map[string]string{{"Path": path, "UpdateType": "Created"}},
	})
	if err != nil {
		return errPermanent{err}
	}
	return j.post(ctx, base+"/Library/Media/Updated", apiKey, payload)
}

func (j Jellyfin) post(ctx context.Context, endpoint, apiKey string, payload []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return errPermanent{errors.New("jellyfin: build request")}
	}
	if apiKey != "" {
		req.Header.Set("X-Emby-Token", apiKey)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	_, err = doRequest(j.Client, req, "jellyfin")
	return err
}

func isNotSupported(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.HasSuffix(msg, "HTTP 404") || strings.HasSuffix(msg, "HTTP 405")
}

func (j Jellyfin) log() *slog.Logger {
	if j.Log != nil {
		return j.Log
	}
	return slog.Default()
}
