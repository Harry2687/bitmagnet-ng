package responder

import (
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/time/rate"
)

type Params struct {
	fx.In
	Config           Config
	KTable           ktable.Table
	DiscoveredNodes  concurrency.BatchingChannel[ktable.Node]           `name:"dht_discovered_nodes"`
	DiscoveredHashes concurrency.BatchingChannel[ktable.DiscoveredHash] `name:"dht_discovered_hashes" optional:"true"`
	Logger           *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Responder         Responder
	QueryDuration     prometheus.Collector `group:"prometheus_collectors"`
	QuerySuccessTotal prometheus.Collector `group:"prometheus_collectors"`
	QueryErrorTotal   prometheus.Collector `group:"prometheus_collectors"`
	QueryConcurrency  prometheus.Collector `group:"prometheus_collectors"`
}

const (
	namespace = "bitmagnet"
	subsystem = "dht_responder"
)

func New(p Params) Result {
	cfg := p.Config.normalized()
	collector := newPrometheusCollector(responderLimiter{
		responder: responder{
			nodeID:                   p.KTable.Origin(),
			kTable:                   p.KTable,
			tokenSecret:              protocol.RandomNodeID().Bytes(),
			sampleInfoHashesInterval: 10,
		},
		limiter: NewLimiter(
			rate.Limit(cfg.OverallRateLimit),
			cfg.OverallBurst,
			rate.Every(cfg.PerIPWindowSize),
			cfg.PerIPBurst,
			cfg.PerIPSize,
			cfg.PerIPTTL,
		),
	})

	var discoveredHashes chan<- ktable.DiscoveredHash
	if p.DiscoveredHashes != nil {
		discoveredHashes = p.DiscoveredHashes.In()
	}

	return Result{
		Responder: responderNodeDiscovery{
			responder: responderLogger{
				responder: collector,
				logger: p.Logger.WithOptions(zap.WrapCore(func(core zapcore.Core) zapcore.Core {
					return zapcore.NewSamplerWithOptions(core, time.Minute, 10, 0)
				})).Named(subsystem),
			},
			discoveredNodes:  p.DiscoveredNodes.In(),
			discoveredHashes: discoveredHashes,
		},
		QueryDuration:     collector.queryDuration,
		QuerySuccessTotal: collector.querySuccessTotal,
		QueryErrorTotal:   collector.queryErrorTotal,
		QueryConcurrency:  collector.queryConcurrency,
	}
}
