package dhtcrawlerfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler/dhtcrawlerhealthcheck"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"dht_crawler",
		configfx.NewConfigModule[dhtcrawler.Config]("dht_crawler", dhtcrawler.NewDefaultConfig()),
		fx.Provide(
			dhtcrawler.New,
			dhtcrawler.NewPeerRefresher,
			dhtcrawler.NewMetadataFetcher,
			dhtcrawler.NewFetchMetadataQueueHandler,
			dhtcrawler.NewDiscoveredNodes,
			dhtcrawler.NewDiscoveredHashes,
			dhtcrawlerhealthcheck.New,
		),
	)
}
