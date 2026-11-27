package limiter

import (
	"context"
	"hash/fnv"
)

// ShardedLimiter partitions rate-limit keys across N independent limiter shards
// using FNV-1a consistent hashing to eliminate single-mutex contention.
type ShardedLimiter struct {
	shards []RateLimiter
}

func NewShardedLimiter(numShards int, factory func() RateLimiter) *ShardedLimiter {
	if numShards <= 0 {
		numShards = 16
	}
	shards := make([]RateLimiter, numShards)
	for i := 0; i < numShards; i++ {
		shards[i] = factory()
	}
	return &ShardedLimiter{shards: shards}
}

func (s *ShardedLimiter) shardFor(key string) RateLimiter {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	idx := h.Sum32() % uint32(len(s.shards))
	return s.shards[idx]
}

func (s *ShardedLimiter) Allow(ctx context.Context, key string) (Result, error) {
	if key == "" {
		return Result{}, ErrKeyRequired
	}
	return s.shardFor(key).Allow(ctx, key)
}

func (s *ShardedLimiter) AllowN(ctx context.Context, key string, n int64) (Result, error) {
	if key == "" {
		return Result{}, ErrKeyRequired
	}
	return s.shardFor(key).AllowN(ctx, key, n)
}

func (s *ShardedLimiter) Algorithm() string {
	return "sharded_" + s.shards[0].Algorithm()
}

func (s *ShardedLimiter) Reset(key string) {
	if key != "" {
		s.shardFor(key).Reset(key)
	}
}
