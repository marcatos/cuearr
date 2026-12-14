package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/marcatos/cuearr/internal/app"
	"github.com/marcatos/cuearr/internal/domain"
	"github.com/marcatos/cuearr/internal/ports"
)

type scriptedNotifier struct {
	delivery ports.WebhookDelivery
	err      error
	secret   string
}

func (s *scriptedNotifier) Notify(_ context.Context, _, secret string, _ ports.JobNotice) (ports.WebhookDelivery, error) {
	s.secret = secret
	return s.delivery, s.err
}

func TestWebhookDeliveriesCountsOkRetriedAndFailed(t *testing.T) {
	d := &app.WebhookDeliveries{}
	d.Record("completed", "j1", "http://h/x", ports.WebhookDelivery{Attempts: 1}, nil)
	d.Record("completed", "j2", "http://h/x", ports.WebhookDelivery{Attempts: 3}, nil)
	for i := 0; i < app.WebhookFailureLimit+5; i++ {
		d.Record("failed", "j3", "https://user:pw@hooks.example:8443/SENTINEL-path?token=SENTINEL-q",
			ports.WebhookDelivery{Attempts: 3, StatusCode: 502, ErrorClass: "http_status", DeliveryID: "abc"}, errors.New("webhook status 502"))
	}
	snap := d.Snapshot()
	if snap["completed"][app.WebhookOK] != 1 || snap["completed"][app.WebhookRetriedOK] != 1 || snap["failed"][app.WebhookFailed] != int64(app.WebhookFailureLimit+5) {
		t.Fatalf("snapshot=%v", snap)
	}
	failures := d.Failures()
	if len(failures) != app.WebhookFailureLimit {
		t.Fatalf("failures=%d", len(failures))
	}
	f := failures[0]
	if f.Host != "hooks.example" || f.StatusCode != 502 || f.Attempts != 3 || f.ErrorClass != "http_status" || f.JobID != "j3" {
		t.Fatalf("failure=%+v", f)
	}
	if strings.Contains(f.Host, "SENTINEL") || strings.Contains(f.Host, "pw") {
		t.Fatalf("host leaks: %q", f.Host)
	}
}

func TestEventsPassesSecretAndRecordsDelivery(t *testing.T) {
	hook := &scriptedNotifier{delivery: ports.WebhookDelivery{Attempts: 3, ErrorClass: "timeout"}, err: errors.New("webhook timeout error")}
	d := &app.WebhookDeliveries{}
	events := app.Events{Webhook: hook, Deliveries: d}
	events.AfterJob(context.Background(), domain.Settings{WebhookURL: "http://hooks.example/x", WebhookSecret: "s3cret-value"},
		domain.Job{ID: "j9", Status: domain.JobFailed})
	if hook.secret != "s3cret-value" {
		t.Fatalf("secret not passed: %q", hook.secret)
	}
	if got := d.Snapshot()["failed"][app.WebhookFailed]; got != 1 {
		t.Fatalf("failed count=%d", got)
	}
	if fs := d.Failures(); len(fs) != 1 || fs[0].ErrorClass != "timeout" || fs[0].Host != "hooks.example" {
		t.Fatalf("failures=%+v", fs)
	}
}
