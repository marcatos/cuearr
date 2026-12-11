package auth_test

import (
	"testing"

	"github.com/marcatos/cuearr/internal/adapters/auth"
)

func TestLoginLimiterLocksAfterRepeatedFailures(t *testing.T) {
	limiter := auth.NewLoginLimiter()
	for i := 0; i < 7; i++ {
		if !limiter.Allowed("10.0.0.8") {
			t.Fatal("locked too early")
		}
		limiter.Fail("10.0.0.8")
	}
	limiter.Fail("10.0.0.8")
	if limiter.Allowed("10.0.0.8") {
		t.Fatal("expected lock after 8 failures")
	}
	if !limiter.Allowed("10.0.0.9") {
		t.Fatal("lock applied to another address")
	}
}

func TestLoginLimiterClearsFailuresAfterSuccess(t *testing.T) {
	limiter := auth.NewLoginLimiter()
	limiter.Fail("10.0.0.8")
	limiter.Success("10.0.0.8")
	for i := 0; i < 7; i++ {
		limiter.Fail("10.0.0.8")
	}
	if !limiter.Allowed("10.0.0.8") {
		t.Fatal("success did not clear the failure count")
	}
}
