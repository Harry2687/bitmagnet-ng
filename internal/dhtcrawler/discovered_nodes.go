package dhtcrawler

import (
	"context"
	"net/netip"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	lru "github.com/hashicorp/golang-lru/v2/expirable"
	"go.uber.org/fx"
)

const (
	seenNodesCacheSize = 100_000
	seenNodesCacheTTL  = 10 * time.Minute
)

type seenNodesFilter struct {
	mu    sync.Mutex
	cache *lru.LRU[netip.Addr, bool]
}

func newSeenNodesFilter(size int, ttl time.Duration) *seenNodesFilter {
	return &seenNodesFilter{
		cache: lru.NewLRU[netip.Addr, bool](size, nil, ttl),
	}
}

func (f *seenNodesFilter) testAndAdd(addr netip.Addr) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.cache.Contains(addr) {
		return true
	}

	f.cache.Add(addr, true)

	return false
}

type DiscoveredNodesParams struct {
	fx.In
	Config Config
}

type DiscoveredNodesResult struct {
	fx.Out
	DiscoveredNodes concurrency.BatchingChannel[ktable.Node] `name:"dht_discovered_nodes"`
}

// NewDiscoveredNodes creates the channel for discovered nodes.
// It receives nodes discovered by the crawler, as well as nodes from incoming requests to the DHT server.
// It is provided as a separate service to avoid a circular dependency with the DHT server.
func NewDiscoveredNodes(params DiscoveredNodesParams) DiscoveredNodesResult {
	return DiscoveredNodesResult{
		DiscoveredNodes: concurrency.NewBatchingChannel[ktable.Node](
			int(100*params.Config.ScalingFactor), 10, time.Second/100),
	}
}

type DiscoveredHashesResult struct {
	fx.Out
	DiscoveredHashes concurrency.BatchingChannel[ktable.DiscoveredHash] `name:"dht_discovered_hashes"`
}

// NewDiscoveredHashes creates the channel for infohashes harvested from incoming announce_peer requests.
func NewDiscoveredHashes(params DiscoveredNodesParams) DiscoveredHashesResult {
	return DiscoveredHashesResult{
		DiscoveredHashes: concurrency.NewBatchingChannel[ktable.DiscoveredHash](
			int(100*params.Config.ScalingFactor), 50, time.Second/10),
	}
}

func (c *crawler) filterDiscoveredNodes(ps []ktable.Node) []ktable.Node {
	addrs := make([]netip.Addr, 0, len(ps))
	nodeByAddr := make(map[netip.Addr]ktable.Node, len(ps))

	for _, p := range ps {
		if !p.Addr().IsValid() || p.Addr().Port() == 0 {
			continue
		}

		ip := p.Addr().Addr().Unmap()
		if !c.allowIPv6 && ip.Is6() {
			continue
		}

		if _, dup := nodeByAddr[ip]; dup {
			continue
		}

		if c.seenNodes != nil && c.seenNodes.testAndAdd(ip) {
			continue
		}

		nodeByAddr[ip] = p

		addrs = append(addrs, ip)
	}

	if len(addrs) == 0 {
		return nil
	}

	unknownAddrs := c.kTable.FilterKnownAddrs(addrs)
	if len(unknownAddrs) == 0 {
		return nil
	}

	result := make([]ktable.Node, 0, len(unknownAddrs))

	for _, addr := range unknownAddrs {
		if p, ok := nodeByAddr[addr]; ok {
			result = append(result, p)
		}
	}

	return result
}

func (c *crawler) runDiscoveredNodes(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ps := <-c.discoveredNodes.Out():
			if c.isPaused() {
				continue
			}

			// For any newly discovered node not already seen or in the routing table,
			// dispatch to whichever pipeline channel accepts it first.
			for _, p := range c.filterDiscoveredNodes(ps) {
				select {
				case <-ctx.Done():
					return
				case c.nodesForFindNode.In() <- p:
				case c.nodesForSampleInfoHashes.In() <- p:
				case c.nodesForPing.In() <- p:
				}
			}
		}
	}
}

func (c *crawler) runDiscoveredHashes(ctx context.Context) {
	if c.discoveredHashes == nil {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case hs := <-c.discoveredHashes.Out():
			if c.isPaused() {
				continue
			}

			for _, h := range hs {
				if h.InfoHash.IsZero() || c.ignoreHashes.testAndAdd(h.InfoHash) {
					continue
				}

				nodeAddr := h.Node
				if !nodeAddr.IsValid() || nodeAddr.Port() == 0 {
					nodeAddr = h.Peer
				}

				select {
				case <-ctx.Done():
					return
				case c.infoHashTriage.In() <- nodeHasPeersForHash{
					infoHash:   h.InfoHash,
					node:       nodeAddr,
					directPeer: h.Peer,
				}:
				}
			}
		}
	}
}
