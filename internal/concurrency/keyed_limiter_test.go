package concurrency

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestAddrKeyedLimiter(t *testing.T) {
	t.Parallel()

	lim := NewAddrKeyedLimiter(rate.Every(time.Hour), 2, 1024, time.Minute)
	addr1 := netip.MustParseAddr("192.0.2.1")
	addr2 := netip.MustParseAddr("192.0.2.2")

	assert.True(t, lim.Allow(addr1))
	assert.True(t, lim.Allow(addr1))
	assert.False(t, lim.Allow(addr1))

	// Different IP has an independent bucket.
	assert.True(t, lim.Allow(addr2))
	require.NoError(t, lim.Wait(t.Context(), addr2))
}

func TestAddrKeyedLimiterConcurrent(t *testing.T) {
	t.Parallel()

	lim := NewAddrKeyedLimiter(rate.Inf, 10, 4096, time.Minute)

	var wg sync.WaitGroup

	for g := range 8 {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			for i := range 200 {
				addr := netip.AddrFrom4([4]byte{198, 51, byte(id), byte(i)})
				assert.True(t, lim.Allow(addr))
			}
		}(g)
	}

	wg.Wait()
}
