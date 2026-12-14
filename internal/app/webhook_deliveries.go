package app

import (
	"net/url"
	"sync"
	"time"

	"github.com/marcatos/cuearr/internal/ports"
)

// Webhook delivery results for cuearr_webhook_deliveries_total.
const (
	WebhookOK        = "ok"
	WebhookRetriedOK = "retried_ok"
	WebhookFailed    = "failed"
)

// WebhookFailureLimit is how many failed deliveries diagnostics keep.
const WebhookFailureLimit = 20

// WebhookDeliveries counts webhook outcomes by event and result since start
// and keeps the most recent failures in memory (no persistent outbox).
type WebhookDeliveries struct {
	mu       sync.Mutex
	counts   map[string]map[string]int64
	failures []ports.WebhookFailure
	now      func() time.Time
}

// Record counts one delivery. err nil with more than one attempt is
// retried_ok; any error is failed and is kept with the URL host only.
func (d *WebhookDeliveries) Record(event, jobID, rawURL string, delivery ports.WebhookDelivery, err error) {
	if d == nil {
		return
	}
	result := WebhookOK
	switch {
	case err != nil:
		result = WebhookFailed
	case delivery.Attempts > 1:
		result = WebhookRetriedOK
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.counts == nil {
		d.counts = map[string]map[string]int64{}
	}
	if d.counts[event] == nil {
		d.counts[event] = map[string]int64{}
	}
	d.counts[event][result]++
	if err == nil {
		return
	}
	now := time.Now
	if d.now != nil {
		now = d.now
	}
	class := delivery.ErrorClass
	if class == "" {
		class = "unknown"
	}
	d.failures = append(d.failures, ports.WebhookFailure{
		At: now().UTC(), Event: event, JobID: jobID, DeliveryID: delivery.DeliveryID,
		Host: webhookHost(rawURL), StatusCode: delivery.StatusCode, ErrorClass: class, Attempts: delivery.Attempts,
	})
	if len(d.failures) > WebhookFailureLimit {
		d.failures = append([]ports.WebhookFailure(nil), d.failures[len(d.failures)-WebhookFailureLimit:]...)
	}
}

// Snapshot returns counts by event and result.
func (d *WebhookDeliveries) Snapshot() map[string]map[string]int64 {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]map[string]int64, len(d.counts))
	for event, results := range d.counts {
		out[event] = make(map[string]int64, len(results))
		for result, n := range results {
			out[event][result] = n
		}
	}
	return out
}

// Failures returns the recent failed deliveries, newest first.
func (d *WebhookDeliveries) Failures() []ports.WebhookFailure {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]ports.WebhookFailure, 0, len(d.failures))
	for i := len(d.failures) - 1; i >= 0; i-- {
		out = append(out, d.failures[i])
	}
	return out
}

func webhookHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
