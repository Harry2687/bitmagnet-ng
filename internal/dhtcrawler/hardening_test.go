package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/concurrency"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht/client"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht/ktable"
	ktable_mocks "github.com/bitmagnet-io/bitmagnet/internal/protocol/dht/ktable/mocks"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/metainfo"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/metainfo/metainforequester"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type stubDHTClient struct {
	pingErr             error
	sampleInfoHashesErr error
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

func (stubDHTClient) GetPeersScrape(
	context.Context,
	netip.AddrPort,
	protocol.ID,
) (client.GetPeersScrapeResult, error) {
	return client.GetPeersScrapeResult{}, nil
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
