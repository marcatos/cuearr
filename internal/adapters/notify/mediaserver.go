package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// refreshAttempts matches the webhook rule: one try plus two retries after a
// network error or HTTP 5xx.
const refreshAttempts = 3

var refreshBackoff = 500 * time.Millisecond

// errPermanent marks a response that a retry cannot fix (4xx, auth failure).
type errPermanent struct{ err error }

func (e errPermanent) Error() string { return e.err.Error() }
func (e errPermanent) Unwrap() error { return e.err }

// unwrapPermanent drops the retry marker so callers see a plain error.
func unwrapPermanent(err error) error {
	var permanent errPermanent
	if errors.As(err, &permanent) {
		return permanent.err
	}
	return err
}

// ValidateServerURL accepts an absolute http(s) URL with a host and no
// embedded credentials or fragment. It is used for every media-server URL.
func ValidateServerURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("URL scheme must be http or https")
	}
	if parsed.Host == "" {
		return fmt.Errorf("URL needs a host")
	}
	if parsed.User != nil {
		return fmt.Errorf("URL must not embed credentials")
	}
	if parsed.Fragment != "" || parsed.RawQuery != "" {
		return fmt.Errorf("URL must not have a query or fragment")
	}
	return nil
}

// withRetry runs send until it succeeds, returns a permanent error, the
// context ends, or attempts run out.
func withRetry(ctx context.Context, send func() error) error {
	var err error
	for attempt := 1; attempt <= refreshAttempts; attempt++ {
		err = send()
		if err == nil {
			return nil
		}
		var permanent errPermanent
		if errors.As(err, &permanent) || attempt == refreshAttempts {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt) * refreshBackoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errors.Join(err, ctx.Err())
		case <-timer.C:
		}
	}
	return err
}

// doRequest sends req and classifies the outcome. The returned error never
// contains the request URL, so query-string credentials cannot leak.
func doRequest(client *http.Client, req *http.Request, server string) ([]byte, error) {
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return nil, errPermanent{fmt.Errorf("%s request canceled: %w", server, req.Context().Err())}
		}
		return nil, fmt.Errorf("%s request failed: %s", server, transportReason(err))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode >= 500:
		return nil, fmt.Errorf("%s returned HTTP %d", server, resp.StatusCode)
	case resp.StatusCode >= 300:
		return nil, errPermanent{fmt.Errorf("%s returned HTTP %d", server, resp.StatusCode)}
	}
	return body, nil
}

// transportReason drops the *url.Error wrapper, which repeats the full URL.
func transportReason(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return err.Error()
}
