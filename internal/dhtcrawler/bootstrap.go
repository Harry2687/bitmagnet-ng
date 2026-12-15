package dhtcrawler

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
)

const (
	bootstrapLookupTimeout = 5 * time.Second
	bootstrapCacheTTL      = time.Hour
	bootstrapErrorCacheTTL = 5 * time.Minute
)

type bootstrapCacheEntry struct {
	addrs     []netip.AddrPort
	err       error
	expiresAt time.Time
}

type bootstrapResolver struct {
	allowIPv6  bool
	cacheTTL   time.Duration
	errorTTL   time.Duration
	lookupFunc func(ctx context.Context, network, host string) ([]netip.Addr, error)
	now        func() time.Time

	mu    sync.Mutex
	cache map[string]bootstrapCacheEntry
}

func newBootstrapResolver(allowIPv6 bool) *bootstrapResolver {
	return &bootstrapResolver{
		allowIPv6:  allowIPv6,
		cacheTTL:   bootstrapCacheTTL,
		errorTTL:   bootstrapErrorCacheTTL,
		lookupFunc: net.DefaultResolver.LookupNetIP,
		now:        time.Now,
		cache:      make(map[string]bootstrapCacheEntry),
	}
}

func (r *bootstrapResolver) resolve(ctx context.Context, strAddr string) ([]netip.AddrPort, error) {
	// Parse IP literals directly to avoid invoking the system DNS resolver.
	if ap, err := netip.ParseAddrPort(strAddr); err == nil {
		ip := ap.Addr().Unmap()
		if !r.allowIPv6 && ip.Is6() {
			return nil, nil
		}

		return []netip.AddrPort{netip.AddrPortFrom(ip, ap.Port())}, nil
	}

	host, portStr, err := net.SplitHostPort(strAddr)
	if err != nil {
		return nil, err
	}

	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil || port == 0 {
		return nil, fmt.Errorf("invalid bootstrap port %q", portStr)
	}

	now := r.now()

	if entry, ok := r.getCached(strAddr); ok && now.Before(entry.expiresAt) {
		return entry.addrs, entry.err
	}

	network := "ip4"
	if r.allowIPv6 {
		network = "ip"
	}

	lookupCtx, cancel := context.WithTimeout(ctx, bootstrapLookupTimeout)
	defer cancel()

	ips, lookupErr := r.lookupFunc(lookupCtx, network, host)
	if lookupErr != nil {
		r.setCached(strAddr, bootstrapCacheEntry{
			err:       lookupErr,
			expiresAt: r.now().Add(r.errorTTL),
		})

		return nil, lookupErr
	}

	addrs := make([]netip.AddrPort, 0, len(ips))
	seen := make(map[netip.Addr]struct{}, len(ips))

	for _, rawIP := range ips {
		ip := rawIP.Unmap()
		if !ip.IsValid() || (!r.allowIPv6 && ip.Is6()) {
			continue
		}

		if _, dup := seen[ip]; dup {
			continue
		}

		seen[ip] = struct{}{}

		addrs = append(addrs, netip.AddrPortFrom(ip, uint16(port)))
	}

	r.setCached(strAddr, bootstrapCacheEntry{
		addrs:     addrs,
		expiresAt: r.now().Add(r.cacheTTL),
	})

	return addrs, nil
}

func (r *bootstrapResolver) getCached(key string) (bootstrapCacheEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.cache[key]

	return entry, ok
}

func (r *bootstrapResolver) setCached(key string, entry bootstrapCacheEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cache[key] = entry
}

func (c *crawler) reseedBootstrapNodes(ctx context.Context) {
	resolver := c.bootstrapResolver
	if resolver == nil {
		resolver = newBootstrapResolver(false)
	}

	interval := time.Duration(0)

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
			if c.isPaused() {
				interval = 5 * time.Second
				continue
			}

			for _, strAddr := range c.bootstrapNodes {
				addrs, err := resolver.resolve(ctx, strAddr)
				if err != nil {
					c.logger.Warnf("failed to resolve bootstrap node address %s: %s", strAddr, err)
					continue
				}

				for _, addr := range addrs {
					select {
					case <-ctx.Done():
						return
					case c.nodesForPing.In() <- ktable.NewNode(ktable.ID{}, addr):
					}
				}
			}
		}

		interval = c.reseedBootstrapNodesInterval
	}
}
