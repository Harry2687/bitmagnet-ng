package dhtcrawler

import (
	"context"
	"net/netip"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bloom"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/banning"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
)

type crawler struct {
	kTable                       ktable.Table
	client                       client.Client
	metainfoRequester            metainforequester.Requester
	banningChecker               banning.Checker
	bootstrapNodes               []string
	bootstrapResolver            *bootstrapResolver
	allowIPv6                    bool
	reseedBootstrapNodesInterval time.Duration
	getOldestNodesInterval       time.Duration
	oldPeerThreshold             time.Duration
	discoveredNodes              concurrency.BatchingChannel[ktable.Node]
	discoveredHashes             concurrency.BatchingChannel[ktable.DiscoveredHash]
	seenNodes                    *seenNodesFilter
	failedPeers                  *failedPeersCache
	metaInfoTimeout              time.Duration
	nodesForPing                 concurrency.BufferedConcurrentChannel[ktable.Node]
	nodesForFindNode             concurrency.BufferedConcurrentChannel[ktable.Node]
	nodesForSampleInfoHashes     concurrency.BufferedConcurrentChannel[ktable.Node]
	infoHashTriage               concurrency.BatchingChannel[nodeHasPeersForHash]
	getPeers                     concurrency.BufferedConcurrentChannel[nodeHasPeersForHash]
	scrape                       concurrency.BufferedConcurrentChannel[nodeHasPeersForHash]
	requestMetaInfo              concurrency.BufferedConcurrentChannel[infoHashWithPeers]
	persistTorrents              concurrency.BatchingChannel[infoHashWithMetaInfo]
	persistSources               concurrency.BatchingChannel[infoHashWithScrape]
	rescrapeThreshold            time.Duration
	saveFilesThreshold           uint
	savePieces                   bool
	dao                          *dao.Query
	// ignoreHashes is a thread-safe bloom filter that the crawler keeps in memory,
	// containing every hash it has already encountered.
	// This avoids multiple attempts to crawl the same hash, and takes a lot of load off the database query
	// that checks if a hash has already been indexed.
	ignoreHashes       *ignoreHashes
	blockingManager    blocking.Manager
	classifierRunner   classifier.Runner
	classifierWorkflow string
	preClassifyEnabled bool
	// soughtNodeID is a random node ID used as the target for find_node and sample_infohashes requests.
	// It is rotated every 10 seconds.
	soughtNodeID    *concurrency.AtomicValue[protocol.ID]
	dbSizeMonitor   *dbSizeMonitor
	peerRefreshLoop *peerRefreshLoop
	stopped         chan struct{}
	stopOnce        sync.Once
	done            chan struct{}
	persistedTotal  *prometheus.CounterVec
	preBlockedTotal *prometheus.CounterVec
	logger          *zap.SugaredLogger
}

func (c *crawler) isPaused() bool {
	return c.dbSizeMonitor != nil && c.dbSizeMonitor.isPaused()
}

func (c *crawler) start() {
	if c.done != nil {
		defer close(c.done)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if c.dbSizeMonitor != nil {
		c.dbSizeMonitor.check(ctx)
		go c.dbSizeMonitor.run(ctx)
	}

	if c.peerRefreshLoop != nil {
		go c.peerRefreshLoop.run(ctx)
	}

	var persistWG sync.WaitGroup

	// start the various pipeline workers
	go c.rotateSoughtNodeID(ctx)
	go c.runDiscoveredNodes(ctx)
	go c.runDiscoveredHashes(ctx)
	go c.runPing(ctx)
	go c.runFindNode(ctx)
	go c.getNodesForFindNode(ctx)
	go c.runSampleInfoHashes(ctx)
	go c.getNodesForSampleInfoHashes(ctx)
	go c.runInfoHashTriage(ctx)
	go c.runGetPeers(ctx)
	go c.runRequestMetaInfo(ctx)
	go c.runScrape(ctx)
	go c.reseedBootstrapNodes(ctx)
	go c.getOldNodes(ctx)

	persistWG.Add(2)

	go func() {
		defer persistWG.Done()
		c.runPersistTorrents(ctx)
	}()

	go func() {
		defer persistWG.Done()
		c.runPersistSources(ctx)
	}()

	<-c.stopped
	cancel()

	// Wait briefly for in-flight persistence writes to finish cleanly.
	persistDone := make(chan struct{})

	go func() {
		defer close(persistDone)
		persistWG.Wait()
	}()

	select {
	case <-persistDone:
	case <-time.After(10 * time.Second):
	}
}

type nodeHasPeersForHash struct {
	infoHash   protocol.ID
	node       netip.AddrPort
	directPeer netip.AddrPort
}

type infoHashWithMetaInfo struct {
	nodeHasPeersForHash
	metaInfo metainfo.Info
	scrape   *infoHashWithScrape
}

type infoHashWithPeers struct {
	nodeHasPeersForHash
	peers []netip.AddrPort
}

type infoHashWithScrape struct {
	nodeHasPeersForHash
	bfsd bloom.Filter
	bfpe bloom.Filter
}

func (c *crawler) rotateSoughtNodeID(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
			c.soughtNodeID.Set(protocol.RandomNodeID())
		}
	}
}
