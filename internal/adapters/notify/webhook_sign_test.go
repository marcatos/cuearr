package notify_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/marcatos/cuearr/internal/adapters/notify"
	"github.com/marcatos/cuearr/internal/ports"
)

const signSecret = "SENTINEL-webhook-secret-9f3a"

// independentHMAC is what a receiver computes, without Cuearr's Sign helper.
func independentHMAC(secret, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestWebhookSignsBodyWithTimestampAndKeepsDeliveryIDAcrossRetries(t *testing.T) {
	var mu sync.Mutex
	var ids []string
	hits := 0
	fixed := time.Unix(1_800_000_000, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		ts := r.Header.Get(notify.HeaderTimestamp)
		sig := r.Header.Get(notify.HeaderSignature)
		if ts != strconv.FormatInt(fixed.Unix(), 10) {
			t.Errorf("timestamp=%q", ts)
		}
		if !hmac.Equal([]byte(sig), []byte(independentHMAC(signSecret, ts, body))) {
			t.Errorf("signature %q does not verify", sig)
		}
		if strings.Contains(string(body), signSecret) || strings.Contains(sig, signSecret) {
			t.Error("secret sent on the wire")
		}
		mu.Lock()
		ids = append(ids, r.Header.Get(notify.HeaderDelivery))
		hits++
		n := hits
		mu.Unlock()
		if n < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	hook := notify.Webhook{Client: server.Client(), Attempts: 3, Backoff: time.Millisecond, Now: func() time.Time { return fixed }}
	d, err := hook.Notify(context.Background(), server.URL, signSecret, ports.JobNotice{Event: "completed", JobID: "j1"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Attempts != 2 || d.StatusCode != 200 || d.DeliveryID == "" {
		t.Fatalf("delivery=%+v", d)
	}
	if len(ids) != 2 || ids[0] != ids[1] || ids[0] != d.DeliveryID {
		t.Fatalf("delivery ids=%v want both %q", ids, d.DeliveryID)
	}
	if got := notify.Sign(signSecret, "1800000000", []byte("{}")); got != independentHMAC(signSecret, "1800000000", []byte("{}")) {
		t.Fatalf("Sign=%q", got)
	}
}

func TestWebhookWithoutSecretSendsNoSignature(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(notify.HeaderSignature) != "" || r.Header.Get(notify.HeaderTimestamp) != "" {
			t.Error("signature headers without a secret")
		}
		if r.Header.Get(notify.HeaderDelivery) == "" {
			t.Error("delivery id missing")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	if _, err := (notify.Webhook{Client: server.Client()}).Notify(context.Background(), server.URL, "", ports.JobNotice{Event: "failed"}); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookNetworkErrorIsClassifiedWithoutURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target := server.URL + "/hook/SENTINEL-path-token?token=SENTINEL-query"
	server.Close()
	d, err := (notify.Webhook{Attempts: 2, Backoff: time.Millisecond}).Notify(context.Background(), target, signSecret, ports.JobNotice{Event: "failed"})
	if err == nil {
		t.Fatal("expected error")
	}
	if d.Attempts != 2 || d.ErrorClass != "connection_refused" {
		t.Fatalf("delivery=%+v", d)
	}
	if strings.Contains(err.Error(), "SENTINEL") {
		t.Fatalf("error leaks URL: %v", err)
	}
}
