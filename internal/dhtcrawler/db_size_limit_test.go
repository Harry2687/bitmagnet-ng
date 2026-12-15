package dhtcrawler

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type testGauge struct {
	bits atomic.Uint64
}

func (g *testGauge) Set(v float64) {
	g.bits.Store(math.Float64bits(v))
}

func (g *testGauge) Value() float64 {
	return math.Float64frombits(g.bits.Load())
}

func TestDBSizeMonitor_DisabledWhenLimitZero(t *testing.T) {
	t.Parallel()

	cfg := NewDefaultConfig()
	assert.Zero(t, cfg.DBSizeLimit)
	assert.False(t, cfg.DBPruneOnLimit)
	assert.Equal(t, defaultDBSizeCheckInterval, cfg.DBSizeCheckInterval)
	assert.Equal(t, uint(defaultDBPruneBatchSize), cfg.DBPruneBatchSize)

	m := newDBSizeMonitor(cfg, nil, nil, nil, zap.NewNop().Sugar())
	assert.Nil(t, m)
	assert.False(t, m.isPaused())
}

func TestDBSizeMonitor_PauseResumeAndErrorHandling(t *testing.T) {
	t.Parallel()

	var (
		currentSize atomic.Uint64
		queryErr    atomic.Bool
		pruneCalls  atomic.Int32
	)

	gauge := &testGauge{}

	m := &dbSizeMonitor{
		limit:          1000,
		checkInterval:  time.Millisecond * 10,
		pruneOnLimit:   false,
		pruneBatchSize: 500,
		querySize: func(context.Context) (uint64, error) {
			if queryErr.Load() {
				return 0, errors.New("db unavailable")
			}

			return currentSize.Load(), nil
		},
		pruneOldUnclassified: func(context.Context, uint) (int64, error) {
			pruneCalls.Add(1)
			return 10, nil
		},
		pausedGauge: gauge,
		logger:      zap.NewNop().Sugar(),
	}

	// Below limit: active.
	currentSize.Store(500)
	m.check(t.Context())
	assert.False(t, m.isPaused())
	assert.InDelta(t, 0, gauge.Value(), 0.001)
	assert.Equal(t, int32(0), pruneCalls.Load())

	// At/above limit: paused, and pruning stays disabled.
	currentSize.Store(1000)
	m.check(t.Context())
	assert.True(t, m.isPaused())
	assert.InDelta(t, 1, gauge.Value(), 0.001)
	assert.Equal(t, int32(0), pruneCalls.Load())

	// Query error preserves current paused state.
	queryErr.Store(true)
	currentSize.Store(100)
	m.check(t.Context())
	assert.True(t, m.isPaused())

	// Recovery below limit: resumed.
	queryErr.Store(false)
	currentSize.Store(999)
	m.check(t.Context())
	assert.False(t, m.isPaused())
	assert.InDelta(t, 0, gauge.Value(), 0.001)
}

func TestDBSizeMonitor_PruneOnLimit(t *testing.T) {
	t.Parallel()

	var (
		currentSize atomic.Uint64
		pruneCalls  atomic.Int32
		lastBatch   atomic.Uint64
	)

	m := &dbSizeMonitor{
		limit:          2048,
		checkInterval:  time.Millisecond * 10,
		pruneOnLimit:   true,
		pruneBatchSize: 250,
		querySize: func(context.Context) (uint64, error) {
			return currentSize.Load(), nil
		},
		pruneOldUnclassified: func(_ context.Context, batchSize uint) (int64, error) {
			pruneCalls.Add(1)
			lastBatch.Store(uint64(batchSize))

			return 250, nil
		},
		logger: zap.NewNop().Sugar(),
	}

	currentSize.Store(3000)
	m.check(t.Context())
	assert.True(t, m.isPaused())
	assert.Equal(t, int32(1), pruneCalls.Load())
	assert.Equal(t, uint64(250), lastBatch.Load())

	// Once below limit, pruning is no longer triggered.
	currentSize.Store(1024)
	m.check(t.Context())
	assert.False(t, m.isPaused())
	assert.Equal(t, int32(1), pruneCalls.Load())
}

func TestDBSizeMonitor_ZeroDeletePruneBackoff(t *testing.T) {
	t.Parallel()

	var pruneCalls atomic.Int32

	pausedState := &concurrency.AtomicValue[bool]{}
	m := &dbSizeMonitor{
		limit:          1000,
		pruneOnLimit:   true,
		pruneBatchSize: 100,
		pausedState:    pausedState,
		querySize: func(context.Context) (uint64, error) {
			return 2000, nil
		},
		pruneOldUnclassified: func(context.Context, uint) (int64, error) {
			pruneCalls.Add(1)
			return 0, nil
		},
		logger: zap.NewNop().Sugar(),
	}

	m.check(t.Context())
	assert.True(t, pausedState.Get())
	assert.Equal(t, int32(1), pruneCalls.Load())

	// Subsequent check within backoff window must not spin prune queries returning 0.
	m.check(t.Context())
	assert.Equal(t, int32(1), pruneCalls.Load())
}

func TestDBSizeMonitor_RunLoop(t *testing.T) {
	t.Parallel()

	var currentSize atomic.Uint64

	currentSize.Store(5000)

	m := &dbSizeMonitor{
		limit:         1000,
		checkInterval: 10 * time.Millisecond,
		querySize: func(context.Context) (uint64, error) {
			return currentSize.Load(), nil
		},
		logger: zap.NewNop().Sugar(),
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)
		m.run(ctx)
	}()

	require.Eventually(t, m.isPaused, time.Second, 10*time.Millisecond)

	currentSize.Store(500)
	require.Eventually(t, func() bool {
		return !m.isPaused()
	}, time.Second, 10*time.Millisecond)

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dbSizeMonitor.run did not exit after context cancellation")
	}
}

func TestCrawler_DiscoveredHashesDroppedWhilePaused(t *testing.T) {
	t.Parallel()

	monitor := &dbSizeMonitor{
		limit: 1000,
	}
	monitor.paused.Store(true)

	discoveredHashes := concurrency.NewBatchingChannel[ktable.DiscoveredHash](16, 1, 10*time.Millisecond)
	infoHashTriage := concurrency.NewBatchingChannel[nodeHasPeersForHash](16, 1, 10*time.Millisecond)

	c := &crawler{
		discoveredHashes: discoveredHashes,
		infoHashTriage:   infoHashTriage,
		ignoreHashes:     newIgnoreHashes(1000, 0.001, 0),
		dbSizeMonitor:    monitor,
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go c.runDiscoveredHashes(ctx)

	hash := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	peer := netip.MustParseAddrPort("203.0.113.10:6881")

	// While paused, hash is drained and dropped without adding to triage or ignoreHashes.
	discoveredHashes.In() <- ktable.DiscoveredHash{InfoHash: hash, Peer: peer}

	select {
	case batch := <-infoHashTriage.Out():
		t.Fatalf("expected no hashes triaged while paused, got %d", len(batch))
	case <-time.After(50 * time.Millisecond):
	}

	// Once resumed, the same hash is accepted and forwarded to triage.
	monitor.paused.Store(false)

	discoveredHashes.In() <- ktable.DiscoveredHash{InfoHash: hash, Peer: peer}

	select {
	case batch := <-infoHashTriage.Out():
		require.Len(t, batch, 1)
		assert.Equal(t, hash, batch[0].infoHash)
		assert.Equal(t, peer, batch[0].directPeer)
	case <-time.After(time.Second):
		t.Fatal("expected hash to be forwarded after resuming")
	}
}
