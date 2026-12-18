package dhtcrawler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestStatusCounter(t *testing.T, name string) (*prometheus.CounterVec, func(string) float64) {
	t.Helper()

	cv := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: name,
		Help: "test",
	}, []string{"status"})

	reg := prometheus.NewRegistry()
	require.NoError(t, reg.Register(cv))

	read := func(label string) float64 {
		// Force child initialization so Gather includes the label value even at 0.
		_ = cv.With(prometheus.Labels{"status": label})

		families, err := reg.Gather()
		require.NoError(t, err)

		for _, mf := range families {
			for _, m := range mf.GetMetric() {
				for _, lp := range m.GetLabel() {
					if lp.GetName() == "status" && lp.GetValue() == label {
						return m.GetCounter().GetValue()
					}
				}
			}
		}

		return 0
	}

	return cv, read
}

func TestPeerRefreshLoop(t *testing.T) {
	t.Parallel()

	t.Run("disabled config returns nil loop", func(t *testing.T) {
		t.Parallel()

		cfg := NewDefaultConfig()
		cfg.PeerRefreshEnabled = false

		loop := newPeerRefreshLoop(cfg, nil, &peerRefresher{}, nil, nil, nil)
		assert.Nil(t, loop)
	})

	t.Run("caps batch size at 25 and skips tick while crawler is paused", func(t *testing.T) {
		t.Parallel()

		cfg := NewDefaultConfig()
		cfg.PeerRefreshEnabled = true
		cfg.PeerRefreshBatchSize = 200

		paused := true
		fetchCalls := 0

		loop := newPeerRefreshLoop(cfg, nil, &peerRefresher{}, func() bool { return paused }, nil, nil)
		require.NotNil(t, loop)
		assert.Equal(t, peerRefreshMaxBatchSize, loop.batchSize)

		loop.fetchStale = func(context.Context, time.Time, int) ([]stalePeerCandidate, error) {
			fetchCalls++
			return nil, nil
		}

		loop.tick(t.Context())
		assert.Equal(t, 0, fetchCalls)
	})

	t.Run("cooldown skips recently failed hashes while advancing to newer candidates", func(t *testing.T) {
		t.Parallel()

		h1 := protocol.ID{1}
		h2 := protocol.ID{2}
		h3 := protocol.ID{3}

		now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
		counter, readCount := newTestStatusCounter(t, "test_peer_refreshed_cooldown_total")

		var refreshedBatches [][]protocol.ID

		loop := &peerRefreshLoop{
			enabled:       true,
			batchSize:     2,
			staleAfter:    7 * 24 * time.Hour,
			cooldown:      time.Hour,
			now:           func() time.Time { return now },
			attempted:     make(map[protocol.ID]time.Time),
			statusCounter: counter,
			fetchStale: func(context.Context, time.Time, int) ([]stalePeerCandidate, error) {
				return []stalePeerCandidate{
					{InfoHash: h1, Seeders: model.NewNullUint(0)},
					{InfoHash: h2, Seeders: model.NewNullUint(1)},
					{InfoHash: h3, Seeders: model.NewNullUint(0)},
				}, nil
			},
			refreshBatch: func(_ context.Context, hashes []protocol.ID) ([]PeerRefreshResult, error) {
				refreshedBatches = append(refreshedBatches, append([]protocol.ID(nil), hashes...))

				res := make([]PeerRefreshResult, len(hashes))
				for i, ih := range hashes {
					if ih == h1 {
						res[i] = PeerRefreshResult{InfoHash: ih, Err: errors.New("no peers")}
					} else {
						res[i] = PeerRefreshResult{InfoHash: ih, Seeders: model.NewNullUint(5)}
					}
				}

				return res, nil
			},
		}

		// Tick 1 picks h1 (fails -> enters cooldown) and h2 (succeeds).
		loop.tick(t.Context())
		require.Len(t, refreshedBatches, 1)
		assert.Equal(t, []protocol.ID{h1, h2}, refreshedBatches[0])
		assert.InDelta(t, 1.0, readCount(peerRefreshStatusFailed), 0.001)
		assert.InDelta(t, 1.0, readCount(peerRefreshStatusUpdated), 0.001)

		// Tick 2 skips h1 (still within cooldown) and picks h2, h3.
		now = now.Add(15 * time.Minute)

		loop.tick(t.Context())
		require.Len(t, refreshedBatches, 2)
		assert.Equal(t, []protocol.ID{h2, h3}, refreshedBatches[1])

		// After cooldown expires, h1 becomes eligible again.
		now = now.Add(time.Hour)

		loop.tick(t.Context())
		require.Len(t, refreshedBatches, 3)
		assert.Equal(t, []protocol.ID{h1, h2}, refreshedBatches[2])
	})

	t.Run("reprocessOnChange queues only liveness or validity transitions", func(t *testing.T) {
		t.Parallel()

		hDeadToAlive := protocol.ID{10}
		hAliveToDead := protocol.ID{11}
		hNullToZero := protocol.ID{12}
		hStillAlive := protocol.ID{13}
		hStillDead := protocol.ID{14}

		counter, readCount := newTestStatusCounter(t, "test_peer_refreshed_reprocess_total")

		var enqueued []protocol.ID

		loop := &peerRefreshLoop{
			enabled:           true,
			batchSize:         5,
			staleAfter:        24 * time.Hour,
			cooldown:          time.Hour,
			reprocessOnChange: true,
			now:               time.Now,
			attempted:         make(map[protocol.ID]time.Time),
			statusCounter:     counter,
			fetchStale: func(context.Context, time.Time, int) ([]stalePeerCandidate, error) {
				return []stalePeerCandidate{
					{InfoHash: hDeadToAlive, Seeders: model.NewNullUint(0)},
					{InfoHash: hAliveToDead, Seeders: model.NewNullUint(4)},
					{InfoHash: hNullToZero, Seeders: model.NullUint{}},
					{InfoHash: hStillAlive, Seeders: model.NewNullUint(5)},
					{InfoHash: hStillDead, Seeders: model.NewNullUint(0)},
				}, nil
			},
			refreshBatch: func(context.Context, []protocol.ID) ([]PeerRefreshResult, error) {
				return []PeerRefreshResult{
					{InfoHash: hDeadToAlive, Seeders: model.NewNullUint(8)},
					{InfoHash: hAliveToDead, Seeders: model.NewNullUint(0)},
					{InfoHash: hNullToZero, Seeders: model.NewNullUint(0)},
					{InfoHash: hStillAlive, Seeders: model.NewNullUint(12)},
					{InfoHash: hStillDead, Seeders: model.NewNullUint(0)},
				}, nil
			},
			enqueueReprocess: func(_ context.Context, hashes []protocol.ID) error {
				enqueued = append(enqueued, hashes...)
				return nil
			},
		}

		loop.tick(t.Context())
		assert.Equal(t, []protocol.ID{hDeadToAlive, hAliveToDead, hNullToZero}, enqueued)
		assert.InDelta(t, 5.0, readCount(peerRefreshStatusUpdated), 0.001)
		assert.InDelta(t, 3.0, readCount(peerRefreshStatusReprocessQueued), 0.001)
	})
}
