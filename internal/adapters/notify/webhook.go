package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"syscall"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

// Webhook signing headers. With a secret set, every POST carries
//
//	X-Cuearr-Timestamp: <unix seconds of this attempt>
//	X-Cuearr-Delivery:  <random id, the same on every retry of one notice>
//	X-Cuearr-Signature: sha256=<hex HMAC-SHA256(secret, timestamp + "." + raw body)>
//
// Receivers recompute the HMAC over the exact bytes received, compare in
// constant time, and reject timestamps older than about five minutes.
const (
	HeaderTimestamp = "X-Cuearr-Timestamp"
	HeaderDelivery  = "X-Cuearr-Delivery"
	HeaderSignature = "X-Cuearr-Signature"
)

// Webhook posts job notices as JSON. It retries network errors and HTTP 5xx.
type Webhook struct {
	Client   *http.Client
	Attempts int
	Backoff  time.Duration
	Log      *slog.Logger
	// Now is the clock for X-Cuearr-Timestamp; nil means time.Now.
	Now func() time.Time
}

// Sign returns the X-Cuearr-Signature value for body sent at timestamp.
func Sign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func newDeliveryID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}

func (w Webhook) Notify(ctx context.Context, rawURL, secret string, notice ports.JobNotice) (ports.WebhookDelivery, error) {
	delivery := ports.WebhookDelivery{DeliveryID: newDeliveryID()}
	body, err := json.Marshal(notice)
	if err != nil {
		delivery.ErrorClass = "encode"
		return delivery, fmt.Errorf("encode webhook: %w", err)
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
			delivery.ErrorClass = "canceled"
			return delivery, err
		}
		start := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
		if err != nil {
			delivery.ErrorClass = "invalid_url"
			return delivery, errors.New("webhook: invalid URL")
		}
		delivery.Attempts = attempt
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(HeaderDelivery, delivery.DeliveryID)
		if secret != "" {
			ts := strconv.FormatInt(w.now().Unix(), 10)
			req.Header.Set(HeaderTimestamp, ts)
			req.Header.Set(HeaderSignature, Sign(secret, ts, body))
		}
		resp, err := w.client().Do(req)
		if err != nil {
			delivery.StatusCode = 0
			delivery.ErrorClass = ErrorClass(err)
			last = fmt.Errorf("webhook %s error", delivery.ErrorClass)
			w.log().Warn("webhook attempt failed", "attempt", attempt, "event", notice.Event, "job_id", notice.JobID, "delivery_id", delivery.DeliveryID, "duration_ms", time.Since(start).Milliseconds(), "error_class", delivery.ErrorClass)
		} else {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			delivery.StatusCode = resp.StatusCode
			if resp.StatusCode < 500 {
				if resp.StatusCode >= 300 {
					delivery.ErrorClass = "http_status"
					return delivery, fmt.Errorf("webhook status %d", resp.StatusCode)
				}
				delivery.ErrorClass = ""
				w.log().Info("webhook delivered", "event", notice.Event, "job_id", notice.JobID, "delivery_id", delivery.DeliveryID, "attempt", attempt, "signed", secret != "", "duration_ms", time.Since(start).Milliseconds())
				return delivery, nil
			}
			delivery.ErrorClass = "http_status"
			last = fmt.Errorf("webhook status %d", resp.StatusCode)
			w.log().Warn("webhook attempt failed", "attempt", attempt, "event", notice.Event, "job_id", notice.JobID, "delivery_id", delivery.DeliveryID, "status", resp.StatusCode, "duration_ms", time.Since(start).Milliseconds())
		}
		if attempt == attempts {
			break
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			delivery.ErrorClass = "canceled"
			return delivery, ctx.Err()
		case <-timer.C:
		}
		backoff *= 2
	}
	return delivery, last
}

// ErrorClass names a transport error without its text: net/http errors
// quote the full URL, which may carry a token in its path or query.
func ErrorClass(err error) string {
	var dnsErr *net.DNSError
	var netErr net.Error
	var certErr *tls.CertificateVerificationError
	var recordErr tls.RecordHeaderError
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &dnsErr):
		return "dns"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused"
	case errors.As(err, &certErr), errors.As(err, &recordErr):
		return "tls"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	default:
		return "network"
	}
}

func (w Webhook) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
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
