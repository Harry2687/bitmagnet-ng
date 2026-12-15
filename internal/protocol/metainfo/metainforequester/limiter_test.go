package metainforequester

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

type stubRequester struct {
	inFlight atomic.Int32
	peak     atomic.Int32
	gate     chan struct{}
}

func (s *stubRequester) Request(ctx context.Context, _ protocol.ID, _ netip.AddrPort) (Response, error) {
	cur := s.inFlight.Add(1)
	defer s.inFlight.Add(-1)

	for {
		prev := s.peak.Load()
		if cur <= prev || s.peak.CompareAndSwap(prev, cur) {
			break
		}
	}

	select {
	case <-s.gate:
		return Response{}, nil
	case <-ctx.Done():
		return Response{}, ctx.Err()
	}
}

func TestRequestLimiter_CapsConcurrentRequests(t *testing.T) {
	t.Parallel()

	const maxConcurrent = 3

	stub := &stubRequester{gate: make(chan struct{})}
	rl := requestLimiter{
		requester: stub,
		limiter:   concurrency.NewAddrKeyedLimiter(rate.Inf, 100, 100, time.Minute),
		sem:       make(chan struct{}, maxConcurrent),
	}

	var wg sync.WaitGroup

	errCh := make(chan error, 10)

	for i := range 10 {
		wg.Add(1)

		go func(idx int) {
			defer wg.Done()

			addr := netip.AddrPortFrom(netip.AddrFrom4([4]byte{192, 0, 2, byte(idx + 1)}), 6881)
			_, err := rl.Request(t.Context(), protocol.ID{}, addr)
			errCh <- err
		}(i)
	}

	require.Eventually(t, func() bool {
		return stub.inFlight.Load() == maxConcurrent
	}, time.Second, 5*time.Millisecond)

	assert.Equal(t, int32(maxConcurrent), stub.peak.Load())

	// A request whose context expires while waiting for a slot returns context error.
	waitCtx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	_, err := rl.Request(waitCtx, protocol.ID{}, netip.MustParseAddrPort("192.0.2.99:6881"))
	require.ErrorIs(t, err, context.DeadlineExceeded)

	close(stub.gate)
	wg.Wait()
	close(errCh)

	for reqErr := range errCh {
		require.NoError(t, reqErr)
	}

	assert.LessOrEqual(t, stub.peak.Load(), int32(maxConcurrent))
}
