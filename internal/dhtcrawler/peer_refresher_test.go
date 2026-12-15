package dhtcrawler

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/bits-and-blooms/bloom/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockGetPeersFunc func(
	ctx context.Context,
	addr netip.AddrPort,
	ih protocol.ID,
) (client.GetPeersResult, error)

type mockGetPeersScrapeFunc func(
	ctx context.Context,
	addr netip.AddrPort,
	ih protocol.ID,
) (client.GetPeersScrapeResult, error)

type mockRefreshClient struct {
	getPeersFn       mockGetPeersFunc
	getPeersScrapeFn mockGetPeersScrapeFunc
}

func (*mockRefreshClient) Ping(context.Context, netip.AddrPort) (client.PingResult, error) {
	return client.PingResult{}, nil
}

func (*mockRefreshClient) FindNode(
	context.Context,
	netip.AddrPort,
	protocol.ID,
) (client.FindNodeResult, error) {
	return client.FindNodeResult{}, nil
}

func (m *mockRefreshClient) GetPeers(
	ctx context.Context,
	addr netip.AddrPort,
	ih protocol.ID,
) (client.GetPeersResult, error) {
	if m.getPeersFn != nil {
		return m.getPeersFn(ctx, addr, ih)
	}

	return client.GetPeersResult{}, errors.New("not configured")
}

func (m *mockRefreshClient) GetPeersScrape(
	ctx context.Context,
	addr netip.AddrPort,
	ih protocol.ID,
) (client.GetPeersScrapeResult, error) {
	if m.getPeersScrapeFn != nil {
		return m.getPeersScrapeFn(ctx, addr, ih)
	}

	return client.GetPeersScrapeResult{}, errors.New("missing bloom filter")
}

func (*mockRefreshClient) SampleInfoHashes(
	context.Context,
	netip.AddrPort,
	protocol.ID,
) (client.SampleInfoHashesResult, error) {
	return client.SampleInfoHashesResult{}, nil
}

func newTestBloomFilter(ips ...string) bloom.BloomFilter {
	bf := bloom.New(2048, 2)

	for _, ip := range ips {
		bf.Add(netip.MustParseAddr(ip).AsSlice())
	}

	return *bf
}

func TestPeerRefresher(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	target := protocol.ID{0x10}
	node1Addr := netip.MustParseAddrPort("198.51.100.1:6881")
	node2Addr := netip.MustParseAddrPort("198.51.100.2:6881")
	node1ID := protocol.ID{0x11}
	node2ID := protocol.ID{0x12}

	t.Run("merges BEP 33 scrape bloom filters across responding nodes and persists counts", func(t *testing.T) {
		t.Parallel()

		table := ktable.New(ktable.Params{NodeID: protocol.ID{0x01}}).Table
		table.PutNode(node1ID, node1Addr)

		cl := &mockRefreshClient{
			getPeersFn: func(
				_ context.Context,
				addr netip.AddrPort,
				_ protocol.ID,
			) (client.GetPeersResult, error) {
				if addr == node1Addr {
					return client.GetPeersResult{
						ID: node1ID,
						Nodes: []client.NodeInfo{
							{ID: node2ID, Addr: node2Addr},
						},
					}, nil
				}

				return client.GetPeersResult{ID: node2ID}, nil
			},
			getPeersScrapeFn: func(
				_ context.Context,
				addr netip.AddrPort,
				_ protocol.ID,
			) (client.GetPeersScrapeResult, error) {
				if addr == node1Addr {
					return client.GetPeersScrapeResult{
						ID:        node1ID,
						BfSeeders: newTestBloomFilter("203.0.113.1", "203.0.113.2"),
						BfPeers:   newTestBloomFilter("203.0.113.10"),
					}, nil
				}

				return client.GetPeersScrapeResult{
					ID:        node2ID,
					BfSeeders: newTestBloomFilter("203.0.113.2", "203.0.113.3"),
					BfPeers:   newTestBloomFilter("203.0.113.10", "203.0.113.11"),
				}, nil
			},
		}

		var (
			mu          sync.Mutex
			persisted   bool
			gotSeeders  uint
			gotLeechers uint
		)

		refresher := &peerRefresher{
			kTable: table,
			client: lazy.New(func() (client.Client, error) { return cl, nil }),
			now:    func() time.Time { return fixedNow },
			persistFn: func(_ context.Context, _ protocol.ID, seeders, leechers uint, _ time.Time) error {
				mu.Lock()
				defer mu.Unlock()

				persisted = true
				gotSeeders = seeders
				gotLeechers = leechers

				return nil
			},
		}

		res, err := refresher.RefreshPeers(context.Background(), target)
		require.NoError(t, err)
		assert.True(t, persisted)
		assert.True(t, res.Seeders.Valid)
		assert.True(t, res.Leechers.Valid)
		assert.Equal(t, gotSeeders, res.Seeders.Uint)
		assert.Equal(t, gotLeechers, res.Leechers.Uint)
		assert.Equal(t, uint(3), res.Seeders.Uint)
		assert.Equal(t, uint(2), res.Leechers.Uint)
		require.NotNil(t, res.PeersUpdatedAt)
		assert.Equal(t, fixedNow, *res.PeersUpdatedAt)
	})

	t.Run("falls back to unique GetPeers values when scrape is unsupported", func(t *testing.T) {
		t.Parallel()

		table := ktable.New(ktable.Params{NodeID: protocol.ID{0x01}}).Table
		table.PutNode(node1ID, node1Addr)

		cl := &mockRefreshClient{
			getPeersFn: func(
				_ context.Context,
				_ netip.AddrPort,
				_ protocol.ID,
			) (client.GetPeersResult, error) {
				return client.GetPeersResult{
					ID: node1ID,
					Values: []netip.AddrPort{
						netip.MustParseAddrPort("203.0.113.5:51413"),
						netip.MustParseAddrPort("203.0.113.6:51413"),
					},
				}, nil
			},
		}

		refresher := &peerRefresher{
			kTable: table,
			client: lazy.New(func() (client.Client, error) { return cl, nil }),
			now:    func() time.Time { return fixedNow },
			persistFn: func(context.Context, protocol.ID, uint, uint, time.Time) error {
				return nil
			},
		}

		res, err := refresher.RefreshPeers(context.Background(), target)
		require.NoError(t, err)
		assert.Equal(t, uint(0), res.Seeders.Uint)
		assert.Equal(t, uint(2), res.Leechers.Uint)
	})

	t.Run("returns error and skips persist when no DHT nodes respond", func(t *testing.T) {
		t.Parallel()

		table := ktable.New(ktable.Params{NodeID: protocol.ID{0x01}}).Table
		table.PutNode(node1ID, node1Addr)

		persisted := false
		refresher := &peerRefresher{
			kTable: table,
			client: lazy.New(func() (client.Client, error) { return &mockRefreshClient{}, nil }),
			now:    func() time.Time { return fixedNow },
			persistFn: func(context.Context, protocol.ID, uint, uint, time.Time) error {
				persisted = true
				return nil
			},
		}

		_, err := refresher.RefreshPeers(context.Background(), target)
		require.ErrorIs(t, err, errNoDHTResponse)
		assert.False(t, persisted)
	})

	t.Run("clamps saturated scrape bloom filter without overflowing int4", func(t *testing.T) {
		t.Parallel()

		table := ktable.New(ktable.Params{NodeID: protocol.ID{0x01}}).Table
		table.PutNode(node1ID, node1Addr)

		var saturatedRaw [256]byte
		for i := range saturatedRaw {
			saturatedRaw[i] = 0xff
		}

		saturated := bloom.FromWithM(convertTestBloom(saturatedRaw), 2048, 2)

		cl := &mockRefreshClient{
			getPeersFn: func(context.Context, netip.AddrPort, protocol.ID) (client.GetPeersResult, error) {
				return client.GetPeersResult{ID: node1ID}, nil
			},
			getPeersScrapeFn: func(
				context.Context,
				netip.AddrPort,
				protocol.ID,
			) (client.GetPeersScrapeResult, error) {
				return client.GetPeersScrapeResult{
					ID:        node1ID,
					BfSeeders: *saturated,
					BfPeers:   *saturated,
				}, nil
			},
		}

		refresher := &peerRefresher{
			kTable: table,
			client: lazy.New(func() (client.Client, error) { return cl, nil }),
			now:    func() time.Time { return fixedNow },
			persistFn: func(context.Context, protocol.ID, uint, uint, time.Time) error {
				return nil
			},
		}

		res, err := refresher.RefreshPeers(context.Background(), target)
		require.NoError(t, err)
		assert.LessOrEqual(t, res.Seeders.Uint, uint(math.MaxInt32))
		assert.LessOrEqual(t, res.Leechers.Uint, uint(math.MaxInt32))
	})

	t.Run("rejects batch larger than maximum", func(t *testing.T) {
		t.Parallel()

		refresher := &peerRefresher{}
		hashes := make([]protocol.ID, peerRefreshMaxBatchSize+1)

		_, err := refresher.RefreshPeersBatch(context.Background(), hashes)
		require.ErrorIs(t, err, errTooManyInfoHashes)
	})
}

func convertTestBloom(b [256]byte) []uint64 {
	out := make([]uint64, 32)
	for i := range 32 {
		out[i] = binary.BigEndian.Uint64(b[i*8 : (i+1)*8])
	}

	return out
}
