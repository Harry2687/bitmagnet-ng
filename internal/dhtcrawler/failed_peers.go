package dhtcrawler

import (
	"net/netip"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2/expirable"
)

const (
	failedPeersCacheSize = 50_000
	failedPeersCacheTTL  = 5 * time.Minute
)

// failedPeersCache tracks peers that recently failed metadata handshake/fetch
// so the crawler avoids repeatedly dialing unresponsive peers across torrents.
type failedPeersCache struct {
	mu    sync.Mutex
	cache *lru.LRU[netip.AddrPort, struct{}]
}

func newFailedPeersCache(size int, ttl time.Duration) *failedPeersCache {
	return &failedPeersCache{
		cache: lru.NewLRU[netip.AddrPort, struct{}](size, nil, ttl),
	}
}

func canonicalPeerAddr(addr netip.AddrPort) netip.AddrPort {
	if !addr.IsValid() {
		return addr
	}

	return netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())
}

func (f *failedPeersCache) contains(addr netip.AddrPort) bool {
	if f == nil || !addr.IsValid() {
		return false
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.cache.Contains(canonicalPeerAddr(addr))
}

func (f *failedPeersCache) add(addr netip.AddrPort) {
	if f == nil || !addr.IsValid() {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.cache.Add(canonicalPeerAddr(addr), struct{}{})
}
