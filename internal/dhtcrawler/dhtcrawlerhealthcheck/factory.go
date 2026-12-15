package dhtcrawlerhealthcheck

import (
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/health"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/server"
	"go.uber.org/fx"
)

type Params struct {
	fx.In
	DhtCrawlerActive       *concurrency.AtomicValue[bool]                 `name:"dht_crawler_active"`
	DhtServerLastResponses *concurrency.AtomicValue[server.LastResponses] `name:"dht_server_last_responses"`

	DhtCrawlerPaused *concurrency.AtomicValue[bool] `name:"dht_crawler_paused" optional:"true"`
}

type Result struct {
	fx.Out
	Option health.CheckerOption `group:"health_check_options"`
}

func New(params Params) Result {
	return Result{
		Option: health.WithPeriodicCheck(
			time.Second*10,
			time.Second*1,
			NewCheck(params.DhtCrawlerActive, params.DhtCrawlerPaused, params.DhtServerLastResponses),
		),
	}
}
