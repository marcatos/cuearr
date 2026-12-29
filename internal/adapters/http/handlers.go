package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/auth"
	"github.com/marcatos/cuearr/internal/adapters/notify"
	"github.com/marcatos/cuearr/internal/domain"
)

type jobJSON struct {
	ID                string              `json:"id"`
	Fingerprint       string              `json:"fingerprint"`
	CuePath           string              `json:"cue_path"`
	ImagePath         string              `json:"image_path"`
	OutDir            string              `json:"out_dir,omitempty"`
	Status            string              `json:"status"`
	Engine            string              `json:"engine"`
	Log               string              `json:"log,omitempty"`
	Error             string              `json:"error,omitempty"`
	AttemptCount      int                 `json:"attempt_count"`
	Attempts          []domain.JobAttempt `json:"attempts"`
	CreatedAt         string              `json:"created_at"`
	StartedAt         string              `json:"started_at,omitempty"`
	FinishedAt        string              `json:"finished_at,omitempty"`
	ImportStatus      string              `json:"import_status"`
	ImportError       string              `json:"import_error,omitempty"`
	ImportRequestedAt string              `json:"import_requested_at,omitempty"`
	ImportFinishedAt  string              `json:"import_finished_at,omitempty"`
	LidarrCommandID   int                 `json:"lidarr_command_id,omitempty"`
}

type authSettingsJSON struct {
	PasswordConfigured      bool     `json:"password_configured,omitempty"`
	APIKeySet               bool     `json:"api_key_set,omitempty"`
	OIDCClientSecretSet     bool     `json:"oidc_client_secret_set,omitempty"`
	Password                string   `json:"password,omitempty"`
	APIKey                  string   `json:"api_key,omitempty"`
	OIDCEnabled             bool     `json:"oidc_enabled,omitempty"`
	OIDCIssuer              string   `json:"oidc_issuer,omitempty"`
	OIDCClientID            string   `json:"oidc_client_id,omitempty"`
	OIDCClientSecret        string   `json:"oidc_client_secret,omitempty"`
	OIDCRedirectURL         string   `json:"oidc_redirect_url,omitempty"`
	OIDCAllowedEmailDomains []string `json:"oidc_allowed_email_domains,omitempty"`
}

type settingsJSON struct {
	WatchDirs []string `json:"watch_dirs"`
	OutDir    string   `json:"out_dir"`
	InPlace   bool     `json:"in_place"`
	Engine    string   `json:"engine"`
	// MaxRetries is the maximum total attempt count, including the first attempt.
	MaxRetries              int                  `json:"max_retries"`
	RetryBackoffSec         int                  `json:"retry_backoff_sec"`
	MinFreeMB               int                  `json:"min_free_mb"`
	MetricsEnabled          bool                 `json:"metrics_enabled"`
	TrustedProxies          []string             `json:"trusted_proxies"`
	WebhookURL              string               `json:"webhook_url"`
	WebhookSecretSet        bool                 `json:"webhook_secret_set"`
	PlexRefreshEnabled      bool                 `json:"plex_refresh_enabled"`
	PlexURL                 string               `json:"plex_url"`
	PlexTokenSet            bool                 `json:"plex_token_set"`
	PlexSection             string               `json:"plex_section"`
	PlexPathFrom            string               `json:"plex_path_from"`
	PlexPathTo              string               `json:"plex_path_to"`
	JellyfinRefreshEnabled  bool                 `json:"jellyfin_refresh_enabled"`
	JellyfinURL             string               `json:"jellyfin_url"`
	JellyfinAPIKeySet       bool                 `json:"jellyfin_api_key_set"`
	JellyfinPathFrom        string               `json:"jellyfin_path_from"`
	JellyfinPathTo          string               `json:"jellyfin_path_to"`
	NavidromeRefreshEnabled bool                 `json:"navidrome_refresh_enabled"`
	NavidromeURL            string               `json:"navidrome_url"`
	NavidromeUsername       string               `json:"navidrome_username"`
	NavidromePasswordSet    bool                 `json:"navidrome_password_set"`
	CopySidecarAssets       bool                 `json:"copy_sidecar_assets"`
	CopyArtworkDirs         bool                 `json:"copy_artwork_dirs"`
	LidarrURL               string               `json:"lidarr_url"`
	LidarrAPIKey            string               `json:"lidarr_api_key"`
	LidarrAPIKeySet         bool                 `json:"lidarr_api_key_set"`
	LidarrImportEnabled     bool                 `json:"lidarr_import_enabled"`
	LidarrPathMap           []domain.PathMapRule `json:"lidarr_path_map"`
	LidarrPollIntervalSec   int                  `json:"lidarr_poll_interval_sec"`
	LidarrQueuePollSec      int                  `json:"lidarr_queue_poll_interval_sec"`
	LidarrCommandTimeoutSec int                  `json:"lidarr_command_timeout_sec"`
	Pregap                  string               `json:"pregap,omitempty"`
	Auth                    authSettingsJSON     `json:"auth"`
}

type settingsPutJSON struct {
	WatchDirs []string `json:"watch_dirs"`
	OutDir    string   `json:"out_dir"`
	InPlace   bool     `json:"in_place"`
	Engine    string   `json:"engine"`
	// MaxRetries is the maximum total attempt count, including the first attempt.
	MaxRetries              int                  `json:"max_retries"`
	RetryBackoffSec         int                  `json:"retry_backoff_sec"`
	MinFreeMB               int                  `json:"min_free_mb"`
	MetricsEnabled          bool                 `json:"metrics_enabled"`
	TrustedProxies          []string             `json:"trusted_proxies"`
	WebhookURL              string               `json:"webhook_url"`
	WebhookSecret           string               `json:"webhook_secret"`
	PlexRefreshEnabled      bool                 `json:"plex_refresh_enabled"`
	PlexURL                 string               `json:"plex_url"`
	PlexToken               string               `json:"plex_token"`
	PlexSection             string               `json:"plex_section"`
	PlexPathFrom            string               `json:"plex_path_from"`
	PlexPathTo              string               `json:"plex_path_to"`
	JellyfinRefreshEnabled  bool                 `json:"jellyfin_refresh_enabled"`
	JellyfinURL             string               `json:"jellyfin_url"`
	JellyfinAPIKey          string               `json:"jellyfin_api_key"`
	JellyfinPathFrom        string               `json:"jellyfin_path_from"`
	JellyfinPathTo          string               `json:"jellyfin_path_to"`
	NavidromeRefreshEnabled bool                 `json:"navidrome_refresh_enabled"`
	NavidromeURL            string               `json:"navidrome_url"`
	NavidromeUsername       string               `json:"navidrome_username"`
	NavidromePassword       string               `json:"navidrome_password"`
	CopySidecarAssets       bool                 `json:"copy_sidecar_assets"`
	CopyArtworkDirs         bool                 `json:"copy_artwork_dirs"`
	LidarrURL               string               `json:"lidarr_url"`
	LidarrAPIKey            string               `json:"lidarr_api_key"`
	LidarrImportEnabled     bool                 `json:"lidarr_import_enabled"`
	LidarrPathMap           []domain.PathMapRule `json:"lidarr_path_map"`
	LidarrPollIntervalSec   int                  `json:"lidarr_poll_interval_sec"`
	LidarrQueuePollSec      int                  `json:"lidarr_queue_poll_interval_sec"`
	LidarrCommandTimeoutSec int                  `json:"lidarr_command_timeout_sec"`
	Pregap                  string               `json:"pregap,omitempty"`
	Auth                    *authSettingsJSON    `json:"auth"`
}

func jobToJSON(j domain.Job) jobJSON {
	attempts := append([]domain.JobAttempt(nil), j.AttemptLog...)
	if attempts == nil {
		attempts = []domain.JobAttempt{}
	}
	out := jobJSON{
		ID:           j.ID,
		Fingerprint:  j.Fingerprint,
		CuePath:      j.CuePath,
		ImagePath:    j.ImagePath,
		OutDir:       j.OutDir,
		Status:       j.Status,
		Engine:       j.Engine,
		Log:          j.Log,
		Error:        j.Error,
		AttemptCount: j.AttemptCount,
		Attempts:     attempts,
		CreatedAt:    formatTime(j.CreatedAt),
		ImportStatus: j.ImportStatus,
	}
	if out.ImportStatus == "" {
		out.ImportStatus = domain.ImportNone
	}
	out.ImportError = j.ImportError
	if !j.StartedAt.IsZero() {
		out.StartedAt = formatTime(j.StartedAt)
	}
	if !j.FinishedAt.IsZero() {
		out.FinishedAt = formatTime(j.FinishedAt)
	}
	if !j.ImportRequestedAt.IsZero() {
		out.ImportRequestedAt = formatTime(j.ImportRequestedAt)
	}
	if !j.ImportFinishedAt.IsZero() {
		out.ImportFinishedAt = formatTime(j.ImportFinishedAt)
	}
	out.LidarrCommandID = j.LidarrCommandID
	return out
}

func settingsToJSON(s domain.Settings) settingsJSON {
	return settingsJSON{
		WatchDirs:               s.WatchDirs,
		OutDir:                  s.OutDir,
		InPlace:                 s.InPlace,
		Engine:                  s.Engine,
		MaxRetries:              s.MaxAttempts(),
		RetryBackoffSec:         int(s.RetryBackoff() / time.Second),
		MinFreeMB:               int(s.MinFreeBytes() >> 20),
		MetricsEnabled:          s.MetricsEnabled,
		TrustedProxies:          proxyList(s.TrustedProxies),
		WebhookURL:              s.WebhookURL,
		WebhookSecretSet:        s.WebhookSecret != "",
		PlexRefreshEnabled:      s.PlexRefreshEnabled,
		PlexURL:                 s.PlexURL,
		PlexTokenSet:            s.PlexToken != "",
		PlexSection:             s.PlexSection,
		PlexPathFrom:            s.PlexPathFrom,
		PlexPathTo:              s.PlexPathTo,
		JellyfinRefreshEnabled:  s.JellyfinRefreshEnabled,
		JellyfinURL:             s.JellyfinURL,
		JellyfinAPIKeySet:       s.JellyfinAPIKey != "",
		JellyfinPathFrom:        s.JellyfinPathFrom,
		JellyfinPathTo:          s.JellyfinPathTo,
		NavidromeRefreshEnabled: s.NavidromeRefreshEnabled,
		NavidromeURL:            s.NavidromeURL,
		NavidromeUsername:       s.NavidromeUsername,
		NavidromePasswordSet:    s.NavidromePassword != "",
		CopySidecarAssets:       s.CopySidecarAssets,
		CopyArtworkDirs:         s.CopyArtworkDirs,
		LidarrURL:               s.LidarrURL,
		LidarrAPIKey:            "",
		LidarrAPIKeySet:         s.LidarrAPIKey != "",
		LidarrImportEnabled:     s.LidarrImportEnabled,
		LidarrPathMap:           append([]domain.PathMapRule(nil), s.LidarrPathMap...),
		LidarrPollIntervalSec:   s.LidarrPollIntervalSec,
		LidarrQueuePollSec:      s.LidarrQueuePollInterval(),
		LidarrCommandTimeoutSec: s.CommandTimeoutSeconds(),
		Pregap:                  s.PregapMode(),
		Auth: authSettingsJSON{
			PasswordConfigured:      s.Auth.PasswordHash != "",
			APIKeySet:               s.Auth.APIKey != "",
			OIDCClientSecretSet:     s.Auth.OIDCClientSecret != "",
			OIDCEnabled:             s.Auth.OIDCEnabled,
			OIDCIssuer:              s.Auth.OIDCIssuer,
			OIDCClientID:            s.Auth.OIDCClientID,
			OIDCRedirectURL:         s.Auth.OIDCRedirectURL,
			OIDCAllowedEmailDomains: append([]string(nil), s.Auth.OIDCAllowedEmailDomains...),
		},
	}
}

func mergeAuthSettings(existing domain.AuthSettings, in authSettingsJSON) (domain.AuthSettings, error) {
	out := existing
	out.OIDCEnabled = in.OIDCEnabled
	out.OIDCIssuer = in.OIDCIssuer
	out.OIDCClientID = in.OIDCClientID
	out.OIDCRedirectURL = in.OIDCRedirectURL
	if in.OIDCAllowedEmailDomains != nil {
		out.OIDCAllowedEmailDomains = append([]string(nil), in.OIDCAllowedEmailDomains...)
	}
	if in.OIDCClientSecret != "" {
		out.OIDCClientSecret = in.OIDCClientSecret
	}
	if in.APIKey != "" {
		out.APIKey = in.APIKey
	}
	if in.Password != "" {
		hash, err := auth.HashPassword(in.Password)
		if err != nil {
			return domain.AuthSettings{}, err
		}
		out.PasswordHash = hash
	}
	return out, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json response", "error", err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ctx := r.Context()
	sqliteOK := true
	if s.deps.CheckSQLite != nil {
		if err := s.deps.CheckSQLite(ctx); err != nil {
			sqliteOK = false
			slog.Warn("health sqlite check failed", "error", err.Error())
		}
	}
	shntoolOK := false
	shntoolChecked := false
	if s.deps.CheckShntool != nil {
		shntoolChecked = true
		if err := s.deps.CheckShntool(ctx); err == nil {
			shntoolOK = true
		}
	}
	resp := map[string]any{
		"ok":        sqliteOK,
		"sqlite_ok": sqliteOK,
	}
	if shntoolChecked {
		resp["shntool_ok"] = shntoolOK
	}
	status := http.StatusOK
	if !sqliteOK {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, resp)
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	limit := 100
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = n
	}
	jobs, err := s.deps.Jobs.List(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]jobJSON, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, jobToJSON(j))
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": out})
}

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.deps.CreateJob == nil {
		writeError(w, http.StatusInternalServerError, "create job not configured")
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeRequestError(w, err)
		return
	}
	if req.Path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	job, created, err := s.deps.CreateJob(r.Context(), req.Path)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, domain.ErrImageNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	code := http.StatusCreated
	if !created {
		code = http.StatusOK
	}
	writeJSON(w, code, map[string]any{
		"job":     jobToJSON(job),
		"created": created,
	})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := r.PathValue("id")
	job, err := s.deps.Jobs.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "job not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, jobToJSON(job))
}

func (s *Server) handleRetryJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id := r.PathValue("id")
	job, err := s.deps.Jobs.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "job not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	requeued, err := domain.RequeueFailedJob(job)
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			writeError(w, http.StatusConflict, "job is not failed")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.deps.Jobs.Update(r.Context(), requeued); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "job not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, jobToJSON(requeued))
}

func (s *Server) handleImportJob(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	id := r.PathValue("id")
	slog.Info("job import request started", "operation", "job_import", "job_id", id)
	if s.deps.RequestImport == nil {
		writeError(w, http.StatusInternalServerError, "import not configured")
		slog.Error("job import request failed",
			"operation", "job_import", "job_id", id,
			"duration_ms", time.Since(started).Milliseconds(),
			"error", "import not configured",
		)
		return
	}
	job, err := s.deps.RequestImport(r.Context(), id)
	if err != nil && job.ImportStatus != domain.ImportFailed && job.ImportStatus != domain.ImportImported {
		status := http.StatusInternalServerError
		if errors.Is(err, domain.ErrNotFound) {
			status = http.StatusNotFound
		} else if errors.Is(err, domain.ErrConflict) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		slog.Error("job import request failed",
			"operation", "job_import", "job_id", id,
			"duration_ms", time.Since(started).Milliseconds(),
			"error", err.Error(),
		)
		return
	}
	writeJSON(w, http.StatusOK, jobToJSON(job))
	slog.Info("job import request completed",
		"operation", "job_import", "job_id", id,
		"import_status", job.ImportStatus,
		"duration_ms", time.Since(started).Milliseconds(),
	)
}

func (s *Server) handleScanJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.deps.ScanWatch == nil {
		writeError(w, http.StatusInternalServerError, "scan not configured")
		return
	}
	watchDirs := s.deps.WatchDirs
	if s.deps.RuntimeSettings != nil {
		watchDirs = s.deps.RuntimeSettings().WatchDirs
	}
	if len(watchDirs) == 0 {
		writeError(w, http.StatusBadRequest, "no watch_dirs configured")
		return
	}
	scan := s.deps.ScanWatch
	baseCtx := s.deps.Context
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	s.scanWG.Add(1)
	go func() {
		defer s.scanWG.Done()
		ctx, cancel := context.WithTimeout(baseCtx, 30*time.Minute)
		defer cancel()
		if err := scan(ctx); err != nil {
			slog.Error("background watch scan failed", "error", err.Error())
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "scan started"})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if settings.Engine == "" && s.deps.Engine != "" {
		settings.Engine = s.deps.Engine
	}
	if len(settings.WatchDirs) == 0 && len(s.deps.WatchDirs) > 0 {
		settings.WatchDirs = s.deps.WatchDirs
	}
	writeJSON(w, http.StatusOK, settingsToJSON(settings))
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body settingsPutJSON
	if err := decodeJSON(w, r, &body); err != nil {
		writeRequestError(w, err)
		return
	}
	if body.Engine == "native" {
		writeError(w, http.StatusBadRequest, "native engine is not supported; use shntool")
		return
	}
	proxies, err := domain.NormalizeTrustedProxies(body.TrustedProxies)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, server := range []struct{ name, url string }{
		{"jellyfin_url", body.JellyfinURL},
		{"navidrome_url", body.NavidromeURL},
	} {
		if strings.TrimSpace(server.url) == "" {
			continue
		}
		if err := notify.ValidateServerURL(server.url); err != nil {
			writeError(w, http.StatusBadRequest, server.name+": "+err.Error())
			return
		}
	}
	settings := domain.Settings{
		WatchDirs:                  body.WatchDirs,
		OutDir:                     body.OutDir,
		InPlace:                    body.InPlace,
		Engine:                     body.Engine,
		MaxRetries:                 body.MaxRetries,
		RetryBackoffSec:            body.RetryBackoffSec,
		MinFreeMB:                  body.MinFreeMB,
		MetricsEnabled:             body.MetricsEnabled,
		TrustedProxies:             proxies,
		WebhookURL:                 body.WebhookURL,
		PlexRefreshEnabled:         body.PlexRefreshEnabled,
		PlexURL:                    body.PlexURL,
		PlexSection:                body.PlexSection,
		PlexPathFrom:               body.PlexPathFrom,
		PlexPathTo:                 body.PlexPathTo,
		JellyfinRefreshEnabled:     body.JellyfinRefreshEnabled,
		JellyfinURL:                strings.TrimSpace(body.JellyfinURL),
		JellyfinPathFrom:           body.JellyfinPathFrom,
		JellyfinPathTo:             body.JellyfinPathTo,
		NavidromeRefreshEnabled:    body.NavidromeRefreshEnabled,
		NavidromeURL:               strings.TrimSpace(body.NavidromeURL),
		NavidromeUsername:          strings.TrimSpace(body.NavidromeUsername),
		CopySidecarAssets:          body.CopySidecarAssets,
		CopyArtworkDirs:            body.CopyArtworkDirs,
		LidarrURL:                  body.LidarrURL,
		LidarrImportEnabled:        body.LidarrImportEnabled,
		LidarrPathMap:              append([]domain.PathMapRule(nil), body.LidarrPathMap...),
		LidarrPollIntervalSec:      body.LidarrPollIntervalSec,
		LidarrQueuePollIntervalSec: body.LidarrQueuePollSec,
		LidarrCommandTimeoutSec:    body.LidarrCommandTimeoutSec,
		Pregap:                     body.Pregap,
	}
	settings.MaxRetries = settings.MaxAttempts()
	existing, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings.Auth = existing.Auth
	if body.WatchDirs == nil {
		// watch_dirs omitted (or null): keep what is running instead of
		// silently turning the watcher off. With nothing stored yet that is the
		// CUEARR_WATCH_DIRS / YAML list GET already reports. An explicit []
		// still clears the list.
		settings.WatchDirs = append([]string(nil), existing.WatchDirs...)
		if len(settings.WatchDirs) == 0 {
			settings.WatchDirs = append([]string(nil), s.deps.WatchDirs...)
		}
	}
	settings.LidarrAPIKey = existing.LidarrAPIKey
	if body.LidarrAPIKey != "" {
		settings.LidarrAPIKey = body.LidarrAPIKey
	}
	settings.WebhookSecret = existing.WebhookSecret
	if body.WebhookSecret != "" {
		settings.WebhookSecret = body.WebhookSecret
	}
	settings.PlexToken = existing.PlexToken
	if body.PlexToken != "" {
		settings.PlexToken = body.PlexToken
	}
	settings.JellyfinAPIKey = existing.JellyfinAPIKey
	if body.JellyfinAPIKey != "" {
		settings.JellyfinAPIKey = body.JellyfinAPIKey
	}
	settings.NavidromePassword = existing.NavidromePassword
	if body.NavidromePassword != "" {
		settings.NavidromePassword = body.NavidromePassword
	}
	if body.Auth != nil {
		settings.Auth, err = mergeAuthSettings(existing.Auth, *body.Auth)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := s.deps.Settings.Put(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.deps.ApplySettings != nil {
		if err := s.deps.ApplySettings(r.Context(), settings); err != nil {
			rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			defer cancel()
			if rollbackErr := s.deps.Settings.Put(rollbackCtx, existing); rollbackErr != nil {
				slog.Error("settings rollback failed", "error", rollbackErr.Error())
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, settingsToJSON(settings))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeRequestError(w, err)
		return
	}
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if settings.Auth.PasswordHash == "" {
		writeError(w, http.StatusUnauthorized, "password not configured")
		return
	}
	client := loginClientKey(r, settings.TrustedProxies)
	if s.loginLimit != nil && !s.loginLimit.Allowed(client) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	if !auth.CheckPassword(settings.Auth.PasswordHash, req.Password) {
		if s.loginLimit != nil {
			s.loginLimit.Fail(client)
		}
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if s.loginLimit != nil {
		s.loginLimit.Success(client)
	}
	cookie, err := auth.NewSessionCookie(s.deps.SessionSecret, 7*24*time.Hour, s.deps.CookieSecure)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "session error")
		return
	}
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLidarrTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.deps.TestLidarr == nil {
		writeError(w, http.StatusNotImplemented, "Lidarr test is not configured")
		return
	}
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if settings.LidarrURL == "" || settings.LidarrAPIKey == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "Set the Lidarr URL and API key, save, then test again."})
		return
	}
	version, err := s.deps.TestLidarr(r.Context(), settings.LidarrURL, settings.LidarrAPIKey)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	message := "Lidarr accepted the API key."
	resp := map[string]any{"ok": true, "message": message}
	if version != "" {
		resp["message"] = "Lidarr accepted the API key (Lidarr " + version + ")."
		resp["version"] = version
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleJellyfinTest(w http.ResponseWriter, r *http.Request) {
	if s.deps.TestJellyfin == nil {
		writeError(w, http.StatusNotImplemented, "Jellyfin test is not configured")
		return
	}
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if settings.JellyfinURL == "" || settings.JellyfinAPIKey == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "Set the Jellyfin URL and API key, save, then test again."})
		return
	}
	info, err := s.deps.TestJellyfin(r.Context(), settings.JellyfinURL, settings.JellyfinAPIKey)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	message := "Jellyfin accepted the API key."
	if info != "" {
		message = "Jellyfin accepted the API key (" + info + ")."
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": message})
}

func (s *Server) handleNavidromeTest(w http.ResponseWriter, r *http.Request) {
	if s.deps.TestNavidrome == nil {
		writeError(w, http.StatusNotImplemented, "Navidrome test is not configured")
		return
	}
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if settings.NavidromeURL == "" || settings.NavidromeUsername == "" || settings.NavidromePassword == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "Set the Navidrome URL, username and password, save, then test again."})
		return
	}
	if err := s.deps.TestNavidrome(r.Context(), settings.NavidromeURL, settings.NavidromeUsername, settings.NavidromePassword); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Navidrome accepted the credentials."})
}

func loginClientKey(r *http.Request, trusted []string) string {
	return domain.LoginPeer(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Real-IP"), trusted)
}

func proxyList(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	return append([]string(nil), in...)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if r.Header.Get("X-Cuearr-Request") != "1" {
		writeError(w, http.StatusForbidden, "missing X-Cuearr-Request header")
		return
	}
	http.SetCookie(w, auth.ClearSessionCookie(s.deps.CookieSecure))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePutSettingsAuth(w http.ResponseWriter, r *http.Request) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	settings, err := s.deps.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if settings.Auth.PasswordHash != "" {
		writeError(w, http.StatusForbidden, "auth already configured")
		return
	}
	var req struct {
		Password string `json:"password"`
		APIKey   string `json:"api_key,omitempty"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeRequestError(w, err)
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "password is required")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings.Auth.PasswordHash = hash
	if req.APIKey != "" {
		settings.Auth.APIKey = req.APIKey
	}
	if err := s.deps.Settings.Put(r.Context(), settings); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

const maxRequestBody = 1 << 20

func readRequestBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	body, err := readRequestBody(w, r)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("expected a single JSON value")
	}
	return nil
}

func writeRequestError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid JSON body")
}
