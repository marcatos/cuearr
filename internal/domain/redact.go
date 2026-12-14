package domain

import (
	"net/url"
	"sort"
	"strings"
)

// Redacted replaces every secret in exported diagnostics.
const Redacted = "[REDACTED]"

var secretKeyParts = []string{
	"secret", "token", "password", "passwd", "pwd", "apikey", "api_key", "api-key",
	"hash", "credential", "private", "sessionkey", "session_key", "cookie", "auth_key", "signing",
}

// IsSecretKey reports whether a settings field or environment variable name
// carries a credential (API key, token, password, hash, OIDC or session secret).
func IsSecretKey(name string) bool {
	lower := strings.ToLower(name)
	for _, part := range secretKeyParts {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

// SecretValues lists every credential persisted in Settings. Diagnostics and
// the support bundle scrub these values from free text so they cannot leak
// through an error message or log line.
func (s Settings) SecretValues() []string {
	values := []string{
		s.LidarrAPIKey, s.PlexToken, s.JellyfinAPIKey, s.NavidromePassword, s.WebhookSecret,
		s.Auth.PasswordHash, s.Auth.APIKey, s.Auth.OIDCClientSecret,
	}
	for _, raw := range []string{s.LidarrURL, s.WebhookURL, s.PlexURL, s.JellyfinURL, s.NavidromeURL, s.Auth.OIDCIssuer, s.Auth.OIDCRedirectURL} {
		values = append(values, URLSecrets(raw, false)...)
	}
	values = append(values, URLSecrets(s.WebhookURL, true)...)
	return nonEmpty(values)
}

// URLSecrets returns the credential parts of a URL: userinfo, query values
// and, with path true, the path (webhook URLs often carry the token there).
func URLSecrets(raw string, path bool) []string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil
	}
	var out []string
	if u.User != nil {
		if p, ok := u.User.Password(); ok {
			out = append(out, p)
		}
	}
	for _, vs := range u.Query() {
		out = append(out, vs...)
	}
	if path && strings.Trim(u.Path, "/") != "" {
		out = append(out, u.Path, strings.Trim(u.Path, "/"))
		for _, seg := range strings.Split(u.Path, "/") {
			if len(seg) >= 12 {
				out = append(out, seg)
			}
		}
	}
	return nonEmpty(out)
}

// RedactURL removes userinfo and query values from a URL. With dropPath the
// path is replaced too, leaving scheme and host. Text that is not an absolute
// URL is returned unchanged.
func RedactURL(raw string, dropPath bool) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.Scheme == "" {
		return raw
	}
	var b strings.Builder
	b.WriteString(u.Scheme + "://")
	if u.User != nil {
		b.WriteString(Redacted + "@")
	}
	b.WriteString(u.Host)
	switch {
	case dropPath && strings.Trim(u.Path, "/") != "":
		b.WriteString("/" + Redacted)
	default:
		b.WriteString(u.EscapedPath())
	}
	if u.RawQuery != "" {
		q := u.Query()
		keys := make([]string, 0, len(q))
		for k := range q {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, url.QueryEscape(k)+"="+Redacted)
		}
		b.WriteString("?" + strings.Join(parts, "&"))
	}
	return b.String()
}

// RedactSecretsJSON walks decoded JSON (maps, slices, strings) and returns a
// copy in which every secret-named field is Redacted, every URL is stripped of
// credentials, and webhook URLs keep only scheme and host. Removed values are
// appended to found so callers can scrub them from free text as well.
func RedactSecretsJSON(v any, found *[]string) any {
	return redactJSON("", v, found)
}

func redactJSON(key string, v any, found *[]string) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, child := range t {
			out[k] = redactJSON(k, child, found)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			out[i] = redactJSON(key, child, found)
		}
		return out
	case string:
		if t == "" {
			return t
		}
		if IsSecretKey(key) {
			*found = append(*found, t)
			return Redacted
		}
		webhook := strings.Contains(strings.ToLower(key), "webhook")
		if strings.Contains(t, "://") {
			*found = append(*found, URLSecrets(t, webhook)...)
			return RedactURL(t, webhook)
		}
		return t
	default:
		return v
	}
}

// ScrubText replaces every secret value of at least six bytes in text.
// Shorter values are too likely to be ordinary words or host names.
// Longer secrets are replaced first so a secret that contains another is
// removed whole.
func ScrubText(text string, secrets []string) string {
	list := nonEmpty(secrets)
	sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
	for _, s := range list {
		if len(s) >= 6 {
			text = strings.ReplaceAll(text, s, Redacted)
		}
	}
	return text
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}
