package domain

import (
	"strings"
	"time"
)

const DefaultMaxRetries = 3

// DefaultRetryBackoffSec keeps a failed attempt from being claimed again
// before other queued jobs.
const DefaultRetryBackoffSec = 15

// DefaultMinFreeMB is the free-space floor before a decode or split.
const DefaultMinFreeMB = 256

// DefaultCommandTimeoutSec waits long enough for a large album import.
const DefaultCommandTimeoutSec = 600

type AuthSettings struct {
	PasswordHash            string   `json:"password_hash,omitempty"`
	APIKey                  string   `json:"api_key,omitempty"`
	OIDCEnabled             bool     `json:"oidc_enabled,omitempty"`
	OIDCIssuer              string   `json:"oidc_issuer,omitempty"`
	OIDCClientID            string   `json:"oidc_client_id,omitempty"`
	OIDCClientSecret        string   `json:"oidc_client_secret,omitempty"`
	OIDCRedirectURL         string   `json:"oidc_redirect_url,omitempty"`
	OIDCAllowedEmailDomains []string `json:"oidc_allowed_email_domains,omitempty"`
}

type PathMapRule struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Settings struct {
	WatchDirs             []string
	OutDir                string
	InPlace               bool
	Engine                string
	LidarrURL             string
	LidarrAPIKey          string
	LidarrImportEnabled   bool
	LidarrPathMap         []PathMapRule
	LidarrPollIntervalSec int
	// LidarrQueuePollIntervalSec reads Lidarr's queue for finished downloads
	// stuck in importPending/importBlocked and enqueues CUE+image albums found
	// there. Zero disables it; positive values below 30 are raised to 30.
	LidarrQueuePollIntervalSec int
	// LidarrCommandTimeoutSec is how long to wait for one DownloadedAlbumsScan.
	// Zero uses DefaultCommandTimeoutSec.
	LidarrCommandTimeoutSec int
	// MaxRetries is the maximum total number of attempts, including the first.
	// Values less than one use DefaultMaxRetries.
	MaxRetries int
	// RetryBackoffSec is how long a failed attempt waits before it can be
	// claimed again. Values below 1 use DefaultRetryBackoffSec.
	RetryBackoffSec int
	// Pregap is "keep" or "drop". Empty means drop.
	Pregap string
	// MinFreeMB is the free-space floor on the output volume before a split.
	// Values below 1 use DefaultMinFreeMB.
	MinFreeMB int
	// MetricsEnabled exposes GET /api/v1/metrics. The route still requires auth.
	MetricsEnabled bool
	// TrustedProxies are CIDRs whose TCP connection may supply X-Forwarded-For
	// or X-Real-IP for the login lock. Empty ignores those headers.
	TrustedProxies []string
	// WebhookURL receives JSON when a job completes, fails, or imports.
	// Empty disables outbound webhooks.
	WebhookURL string
	// WebhookSecret, when set, signs every webhook POST with HMAC-SHA256
	// (X-Cuearr-Timestamp, X-Cuearr-Signature). Write-only in the API.
	WebhookSecret string
	// PlexRefreshEnabled asks Plex to refresh one path after a successful import.
	PlexRefreshEnabled bool
	PlexURL            string
	PlexToken          string
	PlexSection        string
	// PlexPathFrom/To rewrite the published directory into the path Plex sees.
	PlexPathFrom string
	PlexPathTo   string
	// JellyfinRefreshEnabled posts the published folder to Jellyfin after a
	// successful import. JellyfinPathFrom/To rewrite it into Jellyfin's view.
	JellyfinRefreshEnabled bool
	JellyfinURL            string
	JellyfinAPIKey         string
	JellyfinPathFrom       string
	JellyfinPathTo         string
	// NavidromeRefreshEnabled starts a Navidrome (Subsonic) library scan after
	// a successful import. Navidrome has no per-folder refresh.
	NavidromeRefreshEnabled bool
	NavidromeURL            string
	NavidromeUsername       string
	NavidromePassword       string
	// CopySidecarAssets copies allowlisted artwork (cover/folder/front/album
	// .jpg/.png) and rip logs (*.log, *.accurip) from the source folder into
	// the published album folder. Off by default.
	CopySidecarAssets bool
	// CopyArtworkDirs includes allowlisted artwork folders. Off by default.
	CopyArtworkDirs bool
	Auth            AuthSettings
}

func (s Settings) CommandTimeoutSeconds() int {
	return int(s.CommandTimeout() / time.Second)
}

func (s Settings) CommandTimeout() time.Duration {
	seconds := s.LidarrCommandTimeoutSec
	if seconds <= 0 {
		seconds = DefaultCommandTimeoutSec
	}
	if seconds > 24*60*60 {
		seconds = 24 * 60 * 60
	}
	return time.Duration(seconds) * time.Second
}

func (s Settings) PregapMode() string {
	if s.Pregap == PregapKeep {
		return PregapKeep
	}
	return PregapDrop
}

func (s Settings) MaxAttempts() int {
	if s.MaxRetries < 1 {
		return DefaultMaxRetries
	}
	return s.MaxRetries
}

func (s Settings) PlexPath(published string) string {
	return rewritePrefix(published, s.PlexPathFrom, s.PlexPathTo)
}

// JellyfinPath rewrites the published directory into the path Jellyfin sees.
func (s Settings) JellyfinPath(published string) string {
	return rewritePrefix(published, s.JellyfinPathFrom, s.JellyfinPathTo)
}

func rewritePrefix(published, fromPrefix, toPrefix string) string {
	from := strings.TrimRight(fromPrefix, `/\`)
	if from == "" || !strings.HasPrefix(published, from) {
		return published
	}
	rest := published[len(from):]
	return strings.TrimRight(toPrefix, `/\`) + rest
}

func (s Settings) MinFreeBytes() uint64 {
	mb := s.MinFreeMB
	if mb < 1 {
		mb = DefaultMinFreeMB
	}
	if mb > 1024*1024 {
		mb = 1024 * 1024
	}
	return uint64(mb) << 20
}

func (s Settings) RetryBackoff() time.Duration {
	seconds := s.RetryBackoffSec
	if seconds < 1 {
		seconds = DefaultRetryBackoffSec
	}
	if seconds > 60*60 {
		seconds = 60 * 60
	}
	return time.Duration(seconds) * time.Second
}

func MapLidarrPath(path string, rules []PathMapRule) string {
	for _, rule := range rules {
		if rule.From == "" {
			continue
		}
		from := strings.TrimRight(rule.From, `/\`)
		if strings.HasPrefix(path, from) {
			rest := path[len(from):]
			if rest == "" {
				return rule.To
			}
			if rest[0] == '/' || rest[0] == '\\' {
				return strings.TrimRight(rule.To, `/\`) + rest
			}
		}
	}
	return path
}
