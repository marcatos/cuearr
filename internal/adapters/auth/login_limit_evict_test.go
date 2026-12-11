package auth

import (
	"testing"
	"time"
)

func TestLoginLimiterEvictsStaleFailures(t *testing.T) {
	now := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	limiter := NewLoginLimiter()
	limiter.now = func() time.Time { return now }
	limiter.Fail("10.0.0.8")
	now = now.Add(loginStateTTL + time.Second)
	if !limiter.Allowed("10.0.0.9") {
		t.Fatal("unrelated address locked")
	}
	if _, ok := limiter.states["10.0.0.8"]; ok {
		t.Fatal("stale failure was kept")
	}
}

func TestLoginLimiterKeepsActiveLock(t *testing.T) {
	now := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	limiter := NewLoginLimiter()
	limiter.now = func() time.Time { return now }
	for i := 0; i < loginFailureLimit; i++ {
		limiter.Fail("10.0.0.8")
	}
	now = now.Add(time.Minute)
	if limiter.Allowed("10.0.0.8") {
		t.Fatal("lock was evicted early")
	}
}

func TestLoginLimiterEvictsOldestPastCap(t *testing.T) {
	now := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	limiter := NewLoginLimiter()
	limiter.now = func() time.Time { return now }
	orig := loginStateCap
	loginStateCap = 2
	t.Cleanup(func() { loginStateCap = orig })
	limiter.Fail("a")
	now = now.Add(time.Second)
	limiter.Fail("b")
	now = now.Add(time.Second)
	limiter.Fail("c")
	if _, ok := limiter.states["a"]; ok {
		t.Fatal("oldest key kept past the cap")
	}
	if len(limiter.states) != 2 {
		t.Fatalf("len=%d", len(limiter.states))
	}
}
