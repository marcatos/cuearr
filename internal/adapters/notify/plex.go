package notify

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Plex asks one library section to refresh. With a path it requests a targeted
// scan (GET .../refresh?path=...); with an empty path it requests a scan of the
// whole section (GET .../refresh), which is what a Lidarr-imported job needs
// because Lidarr already moved the tracks out of the Cuearr output folder.
type Plex struct {
	Client *http.Client
	Log    *slog.Logger
}

func (p Plex) RefreshPath(ctx context.Context, baseURL, token, section, path string) error {
	start := time.Now()
	endpoint, err := url.Parse(strings.TrimRight(baseURL, "/") + "/library/sections/" + url.PathEscape(section) + "/refresh")
	if err != nil {
		return fmt.Errorf("plex url: %w", err)
	}
	mode := "section"
	if strings.TrimSpace(path) != "" {
		mode = "path"
		query := endpoint.Query()
		query.Set("path", path)
		endpoint.RawQuery = query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.client().Do(req)
	if err != nil {
		p.log().Error("plex refresh failed", "section", section, "mode", mode, "duration_ms", time.Since(start).Milliseconds(), "error", err.Error())
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 300 {
		err := fmt.Errorf("plex refresh status %d", resp.StatusCode)
		p.log().Error("plex refresh failed", "section", section, "mode", mode, "status", resp.StatusCode, "duration_ms", time.Since(start).Milliseconds())
		return err
	}
	p.log().Info("plex refresh requested", "section", section, "mode", mode, "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (p Plex) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return http.DefaultClient
}

func (p Plex) log() *slog.Logger {
	if p.Log != nil {
		return p.Log
	}
	return slog.Default()
}
