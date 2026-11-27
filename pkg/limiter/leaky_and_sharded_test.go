package limiter

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestLeakyBucket_SmoothDrainAndOverflow(t *testing.T) {
	ctx := context.Background()
	lb := NewLeakyBucket(3, 50.0) // 3 capacity, drains 50/sec (1 every 20ms)

	for i := 0; i < 3; i++ {
		res, err := lb.Allow(ctx, "client-1")
		if err != nil || !res.Allowed {
			t.Fatalf("expected request %d to be allowed, got err=%v allowed=%v", i, err, res.Allowed)
		}
	}

	denied, err := lb.Allow(ctx, "client-1")
	if err != nil || denied.Allowed {
		t.Fatalf("expected overflow request to be denied")
	}
	if denied.RetryAfter <= 0 {
		t.Fatalf("expected positive RetryAfter on overflow")
	}

	time.Sleep(30 * time.Millisecond)
	recovered, err := lb.Allow(ctx, "client-1")
	if err != nil || !recovered.Allowed {
		t.Fatalf("expected bucket to drain after 30ms and allow request")
	}
}

func TestShardedLimiter_ConcurrentKeys(t *testing.T) {
	sl := NewShardedLimiter(16, func() RateLimiter {
		return NewTokenBucket(5, 10)
	})
	ctx := context.Background()
	var wg sync.WaitGroup

	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("tenant-%d", id)
			for j := 0; j < 5; j++ {
				res, err := sl.Allow(ctx, key)
				if err != nil || !res.Allowed {
					t.Errorf("unexpected denial for %s on req %d: err=%v", key, j, err)
				}
			}
			res6, _ := sl.Allow(ctx, key)
			if res6.Allowed {
				t.Errorf("expected 6th request for %s to be denied", key)
			}
		}(i)
	}
	wg.Wait()
}
