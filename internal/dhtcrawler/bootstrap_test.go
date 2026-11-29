package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBootstrapResolver_IPLiteralsSkipDNS(t *testing.T) {
	t.Parallel()

	calls := 0
	r := &bootstrapResolver{
		allowIPv6: false,
		cacheTTL:  time.Hour,
		errorTTL:  5 * time.Minute,
		lookupFunc: func(context.Context, string, string) ([]netip.Addr, error) {
			calls++
			return nil, errors.New("DNS should not be called for IP literals")
		},
		now:   time.Now,
		cache: make(map[string]bootstrapCacheEntry),
	}

	addrs, err := r.resolve(t.Context(), "1.2.3.4:6881")
	require.NoError(t, err)
	assert.Equal(t, []netip.AddrPort{netip.MustParseAddrPort("1.2.3.4:6881")}, addrs)
	assert.Zero(t, calls)

	// IPv6 literal is skipped when IPv6 is disabled, still without DNS.
	addrs, err = r.resolve(t.Context(), "[2001:db8::1]:6881")
	require.NoError(t, err)
	assert.Empty(t, addrs)
	assert.Zero(t, calls)

	// IPv6 literal is returned when IPv6 is enabled, still without DNS.
	r.allowIPv6 = true
	addrs, err = r.resolve(t.Context(), "[2001:db8::1]:6881")
	require.NoError(t, err)
	assert.Equal(t, []netip.AddrPort{netip.MustParseAddrPort("[2001:db8::1]:6881")}, addrs)
	assert.Zero(t, calls)
}

func TestBootstrapResolver_CachesSuccessAndFailure(t *testing.T) {
	t.Parallel()

	currentTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	failNext := false

	var lastNetwork string

	r := &bootstrapResolver{
		allowIPv6: false,
		cacheTTL:  time.Hour,
		errorTTL:  5 * time.Minute,
		lookupFunc: func(_ context.Context, network, _ string) ([]netip.Addr, error) {
			calls++
			lastNetwork = network

			if failNext {
				return nil, errors.New("temporary dns error")
			}

			return []netip.Addr{
				netip.MustParseAddr("::ffff:192.0.2.1"),
				netip.MustParseAddr("192.0.2.1"),
				netip.MustParseAddr("2001:db8::1"),
			}, nil
		},
		now:   func() time.Time { return currentTime },
		cache: make(map[string]bootstrapCacheEntry),
	}

	// First call hits DNS with ip4 and deduplicates/unmaps results.
	addrs, err := r.resolve(t.Context(), "router.bittorrent.com:6881")
	require.NoError(t, err)
	assert.Equal(t, "ip4", lastNetwork)
	assert.Equal(t, []netip.AddrPort{netip.MustParseAddrPort("192.0.2.1:6881")}, addrs)
	assert.Equal(t, 1, calls)

	// Second call within TTL uses cache.
	currentTime = currentTime.Add(30 * time.Minute)
	addrs, err = r.resolve(t.Context(), "router.bittorrent.com:6881")
	require.NoError(t, err)
	assert.Equal(t, []netip.AddrPort{netip.MustParseAddrPort("192.0.2.1:6881")}, addrs)
	assert.Equal(t, 1, calls)

	// After TTL expires, next failure is negative-cached for errorTTL.
	currentTime = currentTime.Add(31 * time.Minute)
	failNext = true
	_, err = r.resolve(t.Context(), "router.bittorrent.com:6881")
	require.Error(t, err)
	assert.Equal(t, 2, calls)

	// Repeated call within errorTTL returns cached error without hitting DNS.
	currentTime = currentTime.Add(2 * time.Minute)
	_, err = r.resolve(t.Context(), "router.bittorrent.com:6881")
	require.Error(t, err)
	assert.Equal(t, 2, calls)

	// After errorTTL expires, DNS is retried; dual-stack uses "ip" network.
	currentTime = currentTime.Add(4 * time.Minute)
	failNext = false
	r.allowIPv6 = true
	addrs, err = r.resolve(t.Context(), "router.bittorrent.com:6881")
	require.NoError(t, err)
	assert.Equal(t, "ip", lastNetwork)
	assert.Equal(t, []netip.AddrPort{
		netip.MustParseAddrPort("192.0.2.1:6881"),
		netip.MustParseAddrPort("[2001:db8::1]:6881"),
	}, addrs)
	assert.Equal(t, 3, calls)
}
