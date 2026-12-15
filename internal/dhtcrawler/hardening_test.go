package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	ktable_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable/mocks"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
	bbloom "github.com/bits-and-blooms/bloom/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type stubDHTClient struct {
	pingErr             error
	sampleInfoHashesErr error
	scrapeRes           client.GetPeersScrapeResult
	scrapeErr           error
}

func (s stubDHTClient) Ping(context.Context, netip.AddrPort) (client.PingResult, error) {
	return client.PingResult{}, s.pingErr
}

func (stubDHTClient) FindNode(context.Context, netip.AddrPort, protocol.ID) (client.FindNodeResult, error) {
	return client.FindNodeResult{}, nil
}

func (stubDHTClient) GetPeers(context.Context, netip.AddrPort, protocol.ID) (client.GetPeersResult, error) {
	return client.GetPeersResult{}, nil
}

func (s stubDHTClient) GetPeersScrape(
	context.Context,
	netip.AddrPort,
	protocol.ID,
) (client.GetPeersScrapeResult, error) {
	return s.scrapeRes, s.scrapeErr
}

func (s stubDHTClient) SampleInfoHashes(
	context.Context,
	netip.AddrPort,
	protocol.ID,
) (client.SampleInfoHashesResult, error) {
	return client.SampleInfoHashesResult{}, s.sampleInfoHashesErr
}

func TestRunPing_DropsFailedNodeByID(t *testing.T) {
	t.Parallel()

	nodeID := protocol.RandomNodeID()
	addr := netip.MustParseAddrPort("192.0.2.10:6881")
	table := ktable_mocks.NewTable(t)
	dropped := make(chan ktable.DropNode, 1)

	table.On("BatchCommand", mock.MatchedBy(func(cmd ktable.Command) bool {
		drop, ok := cmd.(ktable.DropNode)
		if !ok {
			return false
		}

		dropped <- drop

		return true
	})).Return()

	ch := concurrency.NewBufferedConcurrentChannel[ktable.Node](1, 1)
	c := &crawler{
		kTable:           table,
		client:           stubDHTClient{pingErr: context.DeadlineExceeded},
		oldPeerThreshold: time.Minute,
		nodesForPing:     ch,
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go c.runPing(ctx)

	ch.In() <- ktable.NewNode(nodeID, addr)

	select {
	case drop := <-dropped:
		assert.Equal(t, nodeID, drop.ID)
	case <-time.After(time.Second):
		t.Fatal("expected failed node to be dropped")
	}
}

func TestRunSampleInfoHashes_KeepsNodeOnKRPCError(t *testing.T) {
	t.Parallel()

	nodeID := protocol.RandomNodeID()
	addr := netip.MustParseAddrPort("192.0.2.11:6881")
	table := ktable_mocks.NewTable(t)
	putCh := make(chan ktable.PutNode, 1)

	table.On("BatchCommand", mock.MatchedBy(func(cmd ktable.Command) bool {
		put, ok := cmd.(ktable.PutNode)
		if !ok {
			return false
		}

		putCh <- put

		return true
	})).Return()

	ch := concurrency.NewBufferedConcurrentChannel[ktable.Node](1, 1)
	sought := &concurrency.AtomicValue[protocol.ID]{}
	sought.Set(protocol.RandomNodeID())

	c := &crawler{
		kTable: table,
		client: stubDHTClient{
			sampleInfoHashesErr: &dht.Error{Code: dht.ErrorCodeMethodUnknown, Msg: "method unknown"},
		},
		nodesForSampleInfoHashes: ch,
		soughtNodeID:             sought,
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go c.runSampleInfoHashes(ctx)

	ch.In() <- ktable.NewNode(nodeID, addr)

	select {
	case put := <-putCh:
		assert.Equal(t, nodeID, put.ID)
		assert.Equal(t, addr, put.Addr)
	case <-time.After(time.Second):
		t.Fatal("expected KRPC error to update node rather than drop it")
	}
}

func TestFilterDiscoveredNodes_SkipsSeenAndInvalidNodes(t *testing.T) {
	t.Parallel()

	table := ktable_mocks.NewTable(t)
	addr1 := netip.MustParseAddrPort("192.0.2.1:6881")
	addr2 := netip.MustParseAddrPort("192.0.2.2:6881")

	table.On("FilterKnownAddrs", []netip.Addr{addr1.Addr(), addr2.Addr()}).
		Return([]netip.Addr{addr1.Addr(), addr2.Addr()}).Once()

	c := &crawler{
		kTable:    table,
		seenNodes: newSeenNodesFilter(100, time.Minute),
	}

	nodes := []ktable.Node{
		ktable.NewNode(protocol.RandomNodeID(), netip.AddrPort{}),
		ktable.NewNode(protocol.RandomNodeID(), netip.MustParseAddrPort("192.0.2.9:0")),
		ktable.NewNode(protocol.RandomNodeID(), addr1),
		ktable.NewNode(protocol.RandomNodeID(), addr1),
		ktable.NewNode(protocol.RandomNodeID(), addr2),
	}

	first := c.filterDiscoveredNodes(nodes)
	require.Len(t, first, 2)
	assert.Equal(t, addr1, first[0].Addr())
	assert.Equal(t, addr2, first[1].Addr())

	// Re-submitting the same nodes within the TTL is filtered without hitting kTable.
	second := c.filterDiscoveredNodes(nodes)
	assert.Empty(t, second)
}

type stubMetaInfoRequester struct {
	fastPeer    netip.AddrPort
	canceledCnt atomic.Int32
}

func (s *stubMetaInfoRequester) Request(
	ctx context.Context,
	_ protocol.ID,
	addr netip.AddrPort,
) (metainforequester.Response, error) {
	if addr == s.fastPeer {
		return metainforequester.Response{
			Info: metainfo.Info{Name: "fast-torrent"},
		}, nil
	}

	select {
	case <-ctx.Done():
		s.canceledCnt.Add(1)
		return metainforequester.Response{}, ctx.Err()
	case <-time.After(5 * time.Second):
		return metainforequester.Response{}, errors.New("slow peer timed out")
	}
}

func TestDoRequestMetaInfo_ConcurrentPeersCancelsSlowOnFirstSuccess(t *testing.T) {
	t.Parallel()

	fastPeer := netip.MustParseAddrPort("192.0.2.3:6881")
	req := &stubMetaInfoRequester{fastPeer: fastPeer}
	c := &crawler{
		metainfoRequester: req,
	}

	peers := []netip.AddrPort{
		netip.MustParseAddrPort("192.0.2.1:6881"),
		netip.MustParseAddrPort("192.0.2.2:6881"),
		fastPeer,
		netip.MustParseAddrPort("192.0.2.4:6881"),
	}

	start := time.Now()
	res, err := c.doRequestMetaInfo(t.Context(), protocol.RandomNodeID(), peers)
	require.NoError(t, err)
	assert.Equal(t, "fast-torrent", res.Info.Name)
	assert.Less(t, time.Since(start), time.Second)
	assert.GreaterOrEqual(t, req.canceledCnt.Load(), int32(1))
}

type failingPeerRequester struct {
	attempts atomic.Int32
	delay    time.Duration
}

func (f *failingPeerRequester) Request(
	ctx context.Context,
	_ protocol.ID,
	_ netip.AddrPort,
) (metainforequester.Response, error) {
	f.attempts.Add(1)

	if f.delay > 0 {
		select {
		case <-ctx.Done():
			return metainforequester.Response{}, ctx.Err()
		case <-time.After(f.delay):
		}
	}

	return metainforequester.Response{}, errors.New("connection refused")
}

func TestDoRequestMetaInfo_FailedPeerCacheAndBudget(t *testing.T) {
	t.Parallel()

	t.Run("caches failed peers and skips redialing within TTL", func(t *testing.T) {
		t.Parallel()

		req := &failingPeerRequester{}
		c := &crawler{
			metainfoRequester: req,
			failedPeers:       newFailedPeersCache(100, time.Minute),
			metaInfoTimeout:   time.Second,
		}

		badPeer := netip.MustParseAddrPort("192.0.2.55:6881")
		mappedBadPeer := netip.MustParseAddrPort("[::ffff:192.0.2.55]:6881")

		_, err := c.doRequestMetaInfo(t.Context(), protocol.RandomNodeID(), []netip.AddrPort{badPeer})
		require.Error(t, err)
		assert.Equal(t, int32(1), req.attempts.Load())

		// Subsequent attempt with IPv4-in-IPv6 mapped form of the same peer skips dialing.
		_, err = c.doRequestMetaInfo(t.Context(), protocol.RandomNodeID(), []netip.AddrPort{mappedBadPeer})
		require.ErrorIs(t, err, errAllPeersRecentlyFailed)
		assert.Equal(t, int32(1), req.attempts.Load())
	})

	t.Run("does not cache sibling peers canceled when another peer wins", func(t *testing.T) {
		t.Parallel()

		fastPeer := netip.MustParseAddrPort("192.0.2.60:6881")
		slowPeer := netip.MustParseAddrPort("192.0.2.61:6881")
		cache := newFailedPeersCache(100, time.Minute)
		c := &crawler{
			metainfoRequester: &stubMetaInfoRequester{fastPeer: fastPeer},
			failedPeers:       cache,
			metaInfoTimeout:   time.Second,
		}

		res, err := c.doRequestMetaInfo(
			t.Context(),
			protocol.RandomNodeID(),
			[]netip.AddrPort{slowPeer, fastPeer},
		)
		require.NoError(t, err)
		assert.Equal(t, "fast-torrent", res.Info.Name)
		assert.False(t, cache.contains(slowPeer))
	})

	t.Run("enforces unified per-torrent metadata timeout budget", func(t *testing.T) {
		t.Parallel()

		req := &failingPeerRequester{delay: 5 * time.Second}
		c := &crawler{
			metainfoRequester: req,
			metaInfoTimeout:   80 * time.Millisecond,
		}

		start := time.Now()
		_, err := c.doRequestMetaInfo(
			t.Context(),
			protocol.RandomNodeID(),
			[]netip.AddrPort{netip.MustParseAddrPort("192.0.2.70:6881")},
		)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(start), time.Second)
	})
}

func TestRunRequestMetaInfo_AttachesOpportunisticScrapeWithoutDirectPersistSources(t *testing.T) {
	t.Parallel()

	table := ktable_mocks.NewTable(t)
	table.On("BatchCommand", mock.Anything).Return()

	peer := netip.MustParseAddrPort("192.0.2.80:6881")
	dhtNode := netip.MustParseAddrPort("192.0.2.81:6881")
	hash := protocol.RandomNodeID()

	bfsd := bbloom.New(2048, 2)
	bfsd.Add([]byte("seeder-1"))

	bfpe := bbloom.New(2048, 2)
	bfpe.Add([]byte("peer-1"))
	bfpe.Add([]byte("peer-2"))

	reqCh := concurrency.NewBufferedConcurrentChannel[infoHashWithPeers](1, 1)
	persistTorrentsCh := concurrency.NewBatchingChannel[infoHashWithMetaInfo](10, 1, time.Millisecond)
	persistSourcesCh := concurrency.NewBatchingChannel[infoHashWithScrape](10, 1, time.Millisecond)

	c := &crawler{
		kTable: table,
		client: stubDHTClient{
			scrapeRes: client.GetPeersScrapeResult{
				ID:        protocol.RandomNodeID(),
				BfSeeders: *bfsd,
				BfPeers:   *bfpe,
			},
		},
		metainfoRequester: &stubMetaInfoRequester{fastPeer: peer},
		discoveredNodes:   concurrency.NewBatchingChannel[ktable.Node](1, 1, time.Millisecond),
		requestMetaInfo:   reqCh,
		persistTorrents:   persistTorrentsCh,
		persistSources:    persistSourcesCh,
		metaInfoTimeout:   time.Second,
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go c.runRequestMetaInfo(ctx)

	reqCh.In() <- infoHashWithPeers{
		nodeHasPeersForHash: nodeHasPeersForHash{
			infoHash: hash,
			node:     dhtNode,
		},
		peers: []netip.AddrPort{peer},
	}

	var batch []infoHashWithMetaInfo
	select {
	case batch = <-persistTorrentsCh.Out():
	case <-time.After(time.Second):
		t.Fatal("expected persisted torrent payload")
	}

	require.Len(t, batch, 1)
	assert.Equal(t, hash, batch[0].infoHash)
	assert.Equal(t, "fast-torrent", batch[0].metaInfo.Name)
	require.NotNil(t, batch[0].scrape)
	assert.Equal(t, uint32(1), batch[0].scrape.bfsd.ApproximatedSize())
	assert.Equal(t, uint32(2), batch[0].scrape.bfpe.ApproximatedSize())

	select {
	case extra := <-persistSourcesCh.Out():
		t.Fatalf("did not expect direct persistSources send before torrent persistence: %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
}
