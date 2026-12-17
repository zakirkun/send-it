package ratelimit

import (
	"testing"
	"time"
)

func TestGCRALimiterEnforcesBurstAndRecovers(t *testing.T) {
	limiter := NewGCRALimiter()
	fakeNow := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	limiter.nowFn = func() time.Time { return fakeNow }

	// T0 has burst 10, rate 20/min (1 token every 3s)
	for i := 0; i < 10; i++ {
		d := limiter.Allow("ws_t0", "T0", 1)
		if !d.Allowed {
			t.Fatalf("expected request %d within burst to be allowed", i+1)
		}
	}

	// 11th immediate request must be rejected with RetryAfterSec > 0
	blocked := limiter.Allow("ws_t0", "T0", 1)
	if blocked.Allowed || blocked.RetryAfterSec <= 0 {
		t.Fatalf("expected 11th burst request to be rate-limited, got %+v", blocked)
	}

	// Advance clock by 4 seconds -> 1 token recovered
	fakeNow = fakeNow.Add(4 * time.Second)
	recovered := limiter.Allow("ws_t0", "T0", 1)
	if !recovered.Allowed {
		t.Fatalf("expected request after recovery window to succeed, got %+v", recovered)
	}
}
