package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestLimiterBurstRefillAndIsolation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	now := time.Unix(1_700_000_000, 0)
	l := New(ctx, 2, 2)
	l.now = func() time.Time { return now }

	if d := l.Allow("10.0.0.1"); !d.Allowed || d.Remaining != 1 {
		t.Fatalf("first request should succeed with 1 remaining, got %+v", d)
	}
	if d := l.Allow("10.0.0.1"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("second request should succeed with 0 remaining, got %+v", d)
	}
	if d := l.Allow("10.0.0.1"); d.Allowed {
		t.Fatalf("third request should be rate limited, got %+v", d)
	}
	if d := l.Allow("10.0.0.2"); !d.Allowed {
		t.Fatalf("separate IP should have independent bucket, got %+v", d)
	}

	now = now.Add(600 * time.Millisecond)
	if d := l.Allow("10.0.0.1"); !d.Allowed {
		t.Fatalf("expected token refill after 600ms at 2 rps, got %+v", d)
	}

	now = now.Add(10 * time.Minute)
	l.evictStale(5 * time.Minute)
	l.mu.Lock()
	count := len(l.buckets)
	l.mu.Unlock()
	if count != 0 {
		t.Fatalf("expected stale buckets evicted, found %d", count)
	}
}
