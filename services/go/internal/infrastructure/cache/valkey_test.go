package cache

import (
	"context"
	"testing"
)

func TestHybridLimiterFallbackToLocalGCRA(t *testing.T) {
	limiter := NewHybridLimiter(nil, nil)
	ctx := context.Background()

	// T0 allows burst=10, limit=20/min.
	for i := 0; i < 10; i++ {
		dec := limiter.Allow(ctx, "ws_test_t0", "T0", 1)
		if !dec.Allowed {
			t.Fatalf("expected request %d within burst=10 allowed", i+1)
		}
	}
	decOver := limiter.Allow(ctx, "ws_test_t0", "T0", 1)
	if decOver.Allowed || decOver.RetryAfterSec <= 0 {
		t.Fatalf("expected 11th immediate request denied with RetryAfterSec>0, got %+v", decOver)
	}
}
