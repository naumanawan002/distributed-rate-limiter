package limiter

import (
	"context"
	"sync"
	"time"
)

type leakyState struct {
	water    float64
	lastLeak time.Time
}

// LeakyBucket smooths bursty traffic into a constant drain rate.
type LeakyBucket struct {
	mu       sync.Mutex
	capacity int64
	leakRate float64 // requests drained per second
	buckets  map[string]*leakyState
}

func NewLeakyBucket(capacity int64, leakPerSec float64) *LeakyBucket {
	return &LeakyBucket{
		capacity: capacity,
		leakRate: leakPerSec,
		buckets:  make(map[string]*leakyState),
	}
}

func (lb *LeakyBucket) Algorithm() string {
	return "leaky_bucket"
}

func (lb *LeakyBucket) Reset(key string) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	delete(lb.buckets, key)
}

func (lb *LeakyBucket) Allow(ctx context.Context, key string) (Result, error) {
	return lb.AllowN(ctx, key, 1)
}

func (lb *LeakyBucket) AllowN(ctx context.Context, key string, n int64) (Result, error) {
	if key == "" {
		return Result{}, ErrKeyRequired
	}
	now := time.Now()
	lb.mu.Lock()
	defer lb.mu.Unlock()

	st, ok := lb.buckets[key]
	if !ok {
		st = &leakyState{water: 0, lastLeak: now}
		lb.buckets[key] = st
	}

	elapsed := now.Sub(st.lastLeak).Seconds()
	if elapsed > 0 {
		st.water -= elapsed * lb.leakRate
		if st.water < 0 {
			st.water = 0
		}
		st.lastLeak = now
	}

	if st.water+float64(n) > float64(lb.capacity) {
		excess := (st.water + float64(n)) - float64(lb.capacity)
		retryAfter := time.Duration((excess / lb.leakRate) * float64(time.Second))
		return Result{
			Allowed:    false,
			Limit:      lb.capacity,
			Remaining:  int64(float64(lb.capacity) - st.water),
			ResetAfter: time.Duration((st.water / lb.leakRate) * float64(time.Second)),
			RetryAfter: retryAfter,
			Algorithm:  lb.Algorithm(),
		}, nil
	}

	st.water += float64(n)
	remaining := int64(float64(lb.capacity) - st.water)
	if remaining < 0 {
		remaining = 0
	}
	return Result{
		Allowed:    true,
		Limit:      lb.capacity,
		Remaining:  remaining,
		ResetAfter: time.Duration((st.water / lb.leakRate) * float64(time.Second)),
		Algorithm:  lb.Algorithm(),
	}, nil
}
