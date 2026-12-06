package concurrency

import (
	"context"
	"encoding/binary"
	"hash/fnv"
	"net/netip"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/time/rate"
)

const defaultKeyedLimiterShards = 64

type KeyedLimiter interface {
	Allow(key string) bool
	Wait(ctx context.Context, key string) error
}

type TypedKeyedLimiter[K comparable] interface {
	Allow(key K) bool
	Wait(ctx context.Context, key K) error
}

type limiterShard[K comparable] struct {
	mu  sync.Mutex
	lru *lru.LRU[K, *rate.Limiter]
}

type shardedKeyedLimiter[K comparable] struct {
	shards []limiterShard[K]
	hash   func(K) uint64
	rl     rate.Limit
	burst  int
}

// NewKeyedLimiter creates a 64-shard rate limiter keyed by string.
func NewKeyedLimiter(rl rate.Limit, burst int, size int, ttl time.Duration) KeyedLimiter {
	return NewShardedKeyedLimiter(defaultKeyedLimiterShards, hashString, rl, burst, size, ttl)
}

// NewAddrKeyedLimiter creates a 64-shard rate limiter keyed by netip.Addr without string allocations.
func NewAddrKeyedLimiter(rl rate.Limit, burst int, size int, ttl time.Duration) TypedKeyedLimiter[netip.Addr] {
	return NewShardedKeyedLimiter(defaultKeyedLimiterShards, hashAddr, rl, burst, size, ttl)
}

// NewShardedKeyedLimiter creates a sharded expirable-LRU rate limiter for arbitrary comparable keys.
func NewShardedKeyedLimiter[K comparable](
	shardCount int,
	hashFn func(K) uint64,
	rl rate.Limit,
	burst int,
	size int,
	ttl time.Duration,
) TypedKeyedLimiter[K] {
	if shardCount <= 0 {
		shardCount = defaultKeyedLimiterShards
	}

	perShard := 0
	if size > 0 {
		perShard = max(1, (size+shardCount-1)/shardCount)
	}

	shards := make([]limiterShard[K], shardCount)
	for i := range shards {
		shards[i] = limiterShard[K]{
			lru: lru.NewLRU[K, *rate.Limiter](perShard, nil, ttl),
		}
	}

	return &shardedKeyedLimiter[K]{
		shards: shards,
		hash:   hashFn,
		rl:     rl,
		burst:  burst,
	}
}

func (l *shardedKeyedLimiter[K]) Allow(key K) bool {
	return l.getLimiter(key).Allow()
}

func (l *shardedKeyedLimiter[K]) Wait(ctx context.Context, key K) error {
	return l.getLimiter(key).Wait(ctx)
}

func (l *shardedKeyedLimiter[K]) getLimiter(key K) *rate.Limiter {
	shard := &l.shards[l.hash(key)%uint64(len(l.shards))]

	shard.mu.Lock()
	lim, ok := shard.lru.Get(key)

	if !ok {
		lim = rate.NewLimiter(l.rl, l.burst)
		shard.lru.Add(key, lim)
	}

	shard.mu.Unlock()

	return lim
}

func hashString(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))

	return h.Sum64()
}

func hashAddr(addr netip.Addr) uint64 {
	const prime = 1099511628211

	b := addr.Unmap().As16()
	// FNV-1a over 16 bytes with zero heap allocations.
	var h uint64 = 14695981039346656037

	h ^= binary.LittleEndian.Uint64(b[:8])
	h *= prime
	h ^= binary.LittleEndian.Uint64(b[8:])
	h *= prime

	return h
}
