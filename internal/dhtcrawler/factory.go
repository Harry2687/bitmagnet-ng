package dhtcrawler

import (
	"context"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/server"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/banning"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	Config            Config
	ServerConfig      server.Config
	KTable            ktable.Table
	Client            lazy.Lazy[client.Client]
	MetainfoRequester metainforequester.Requester
	BanningChecker    banning.Checker `name:"metainfo_banning_checker"`
	Search            lazy.Lazy[search.Search]
	Dao               lazy.Lazy[*dao.Query]
	BlockingManager   lazy.Lazy[blocking.Manager]

	ClassifierRunner lazy.Lazy[classifier.Runner] `optional:"true"`
	ClassifierConfig classifier.Config            `optional:"true"`
	PeerRefresher    PeerRefresher                `optional:"true"`

	DiscoveredNodes  concurrency.BatchingChannel[ktable.Node]           `name:"dht_discovered_nodes"`
	DiscoveredHashes concurrency.BatchingChannel[ktable.DiscoveredHash] `name:"dht_discovered_hashes"`
	Logger           *zap.SugaredLogger
}

const (
	metricsNamespace = "bitmagnet"
	metricsSubsystem = "dht_crawler"
	torrentSourceDHT = "dht"
)

type Result struct {
	fx.Out
	Worker worker.Worker `group:"workers"`

	DhtCrawlerActive *concurrency.AtomicValue[bool] `name:"dht_crawler_active"`
	DhtCrawlerPaused *concurrency.AtomicValue[bool] `name:"dht_crawler_paused"`

	PersistedTotal      prometheus.Collector `group:"prometheus_collectors"`
	PreBlockedTotal     prometheus.Collector `group:"prometheus_collectors"`
	DBSizeLimitExceeded prometheus.Collector `group:"prometheus_collectors"`
	PeerRefreshedTotal  prometheus.Collector `group:"prometheus_collectors"`
}

func New(params Params) Result {
	active := &concurrency.AtomicValue[bool]{}
	paused := &concurrency.AtomicValue[bool]{}

	var c crawler

	persistedTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "persisted_total",
		Help:      "A counter of persisted database entities.",
	}, []string{"entity"})

	preBlockedTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "pre_blocked_total",
		Help:      "A counter of torrents blocked before database persistence.",
	}, []string{"reason"})

	dbSizeLimitExceeded := prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "db_size_limit_exceeded",
		Help:      "Whether the DHT crawler is paused due to exceeding db_size_limit (1 = paused, 0 = active).",
	})

	peerRefreshedTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "peer_refreshed_total",
		Help:      "Number of background peer refresh attempts by outcome.",
	}, []string{"status"})

	return Result{
		Worker: worker.NewWorker(
			metricsSubsystem,
			fx.Hook{
				OnStart: func(context.Context) error {
					active.Set(true)
					paused.Set(false)
					scalingFactor := max(1, int(params.Config.ScalingFactor))
					pingCapacity := max(scalingFactor, len(params.Config.BootstrapNodes))
					cl, err := params.Client.Get()
					if err != nil {
						return err
					}
					query, err := params.Dao.Get()
					if err != nil {
						return err
					}
					blockingManager, err := params.BlockingManager.Get()
					if err != nil {
						return err
					}

					var classifierRunner classifier.Runner
					if params.Config.PreClassifyEnabled && params.ClassifierRunner != nil {
						classifierRunner, err = params.ClassifierRunner.Get()
						if err != nil {
							return err
						}
					}

					workflow := params.ClassifierConfig.Workflow
					if workflow == "" {
						workflow = "default"
					}

					allowIPv6 := false

					listenAddr, listenErr := params.ServerConfig.ListenAddr()
					if listenErr == nil && listenAddr.Is6() {
						allowIPv6 = true
					}

					reseedInterval := params.Config.ReseedBootstrapNodesInterval
					if reseedInterval <= 0 {
						reseedInterval = time.Minute * 10
					}

					logger := params.Logger.Named(metricsSubsystem)

					c = crawler{
						kTable:                       params.KTable,
						client:                       cl,
						metainfoRequester:            params.MetainfoRequester,
						banningChecker:               params.BanningChecker,
						bootstrapNodes:               params.Config.BootstrapNodes,
						bootstrapResolver:            newBootstrapResolver(allowIPv6),
						allowIPv6:                    allowIPv6,
						reseedBootstrapNodesInterval: reseedInterval,
						getOldestNodesInterval:       time.Second * 10,
						oldPeerThreshold:             time.Minute * 15,
						discoveredNodes:              params.DiscoveredNodes,
						discoveredHashes:             params.DiscoveredHashes,
						seenNodes: newSeenNodesFilter(
							seenNodesCacheSize,
							seenNodesCacheTTL,
						),
						failedPeers: newFailedPeersCache(
							failedPeersCacheSize,
							failedPeersCacheTTL,
						),
						metaInfoTimeout: defaultMetaInfoTimeout,
						nodesForPing: concurrency.NewBufferedConcurrentChannel[ktable.Node](
							pingCapacity, scalingFactor),
						nodesForFindNode: concurrency.NewBufferedConcurrentChannel[ktable.Node](
							10*scalingFactor, 10*scalingFactor),
						nodesForSampleInfoHashes: concurrency.NewBufferedConcurrentChannel[ktable.Node](
							10*scalingFactor,
							10*scalingFactor,
						),
						infoHashTriage: concurrency.NewBatchingChannel[nodeHasPeersForHash](
							10*scalingFactor, 1000, 20*time.Second),
						getPeers: concurrency.NewBufferedConcurrentChannel[nodeHasPeersForHash](
							10*scalingFactor, 20*scalingFactor),
						scrape: concurrency.NewBufferedConcurrentChannel[nodeHasPeersForHash](
							10*scalingFactor, 20*scalingFactor),
						requestMetaInfo: concurrency.NewBufferedConcurrentChannel[infoHashWithPeers](
							10*scalingFactor,
							40*scalingFactor,
						),
						persistTorrents: concurrency.NewBatchingChannel[infoHashWithMetaInfo](
							1000,
							1000,
							time.Minute,
						),
						persistSources: concurrency.NewBatchingChannel[infoHashWithScrape](
							1000,
							1000,
							time.Minute,
						),
						saveFilesThreshold: params.Config.SaveFilesThreshold,
						savePieces:         params.Config.SavePieces,
						rescrapeThreshold:  params.Config.RescrapeThreshold,
						dao:                query,
						ignoreHashes:       newDefaultIgnoreHashes(),
						blockingManager:    blockingManager,
						classifierRunner:   classifierRunner,
						classifierWorkflow: workflow,
						preClassifyEnabled: params.Config.PreClassifyEnabled,
						soughtNodeID:       &concurrency.AtomicValue[protocol.ID]{},
						dbSizeMonitor: newDBSizeMonitor(
							params.Config,
							query,
							dbSizeLimitExceeded,
							paused,
							logger,
						),
						peerRefreshLoop: newPeerRefreshLoop(
							params.Config,
							query,
							params.PeerRefresher,
							paused.Get,
							peerRefreshedTotal,
							logger,
						),
						stopped:         make(chan struct{}),
						done:            make(chan struct{}),
						persistedTotal:  persistedTotal,
						preBlockedTotal: preBlockedTotal,
						logger:          logger,
					}
					c.soughtNodeID.Set(protocol.RandomNodeID())

					// todo: Fix!
					//nolint:contextcheck
					go c.start()
					return nil
				},
				OnStop: func(ctx context.Context) error {
					active.Set(false)
					paused.Set(false)

					if c.stopped != nil {
						c.stopOnce.Do(func() {
							close(c.stopped)
						})
					}

					if c.done != nil {
						select {
						case <-c.done:
						case <-ctx.Done():
							return ctx.Err()
						}
					}

					return nil
				},
			},
		),
		PersistedTotal:      persistedTotal,
		PreBlockedTotal:     preBlockedTotal,
		DBSizeLimitExceeded: dbSizeLimitExceeded,
		PeerRefreshedTotal:  peerRefreshedTotal,
		DhtCrawlerActive:    active,
		DhtCrawlerPaused:    paused,
	}
}
