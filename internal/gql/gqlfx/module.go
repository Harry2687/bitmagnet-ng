package gqlfx

import (
	"github.com/99designs/gqlgen/graphql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bittorrent"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/config"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/resolvers"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/health"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/metrics/queuemetrics"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/metrics/torrentmetrics"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/prowlarr"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/manager"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/rss"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"graphql",
		fx.Provide(
			config.New,
			httpserver.New,
			func(
				lcfg lazy.Lazy[gql.Config],
			) lazy.Lazy[graphql.ExecutableSchema] {
				return lazy.New(func() (graphql.ExecutableSchema, error) {
					cfg, err := lcfg.Get()
					if err != nil {
						return nil, err
					}

					return gql.NewExecutableSchema(cfg), nil
				})
			},
		),
		fx.Provide(
			func(p Params) Result {
				return Result{
					Resolver: lazy.New(func() (*resolvers.Resolver, error) {
						ch, err := p.Checker.Get()
						if err != nil {
							return nil, err
						}
						s, err := p.Search.Get()
						if err != nil {
							return nil, err
						}
						d, err := p.Dao.Get()
						if err != nil {
							return nil, err
						}
						qmc, err := p.QueueMetricsClient.Get()
						if err != nil {
							return nil, err
						}
						qm, err := p.QueueManager.Get()
						if err != nil {
							return nil, err
						}
						tm, err := p.TorrentMetricsClient.Get()
						if err != nil {
							return nil, err
						}
						pr, err := p.Processor.Get()
						if err != nil {
							return nil, err
						}
						bm, err := p.BlockingManager.Get()
						if err != nil {
							return nil, err
						}
						ss, err := p.SavedSearch.Get()
						if err != nil {
							return nil, err
						}
						rf, err := p.RssFeed.Get()
						if err != nil {
							return nil, err
						}
						pw, err := p.Prowlarr.Get()
						if err != nil {
							return nil, err
						}
						bt, err := p.Bittorrent.Get()
						if err != nil {
							return nil, err
						}
						au, err := p.Auth.Get()
						if err != nil {
							return nil, err
						}
						return &resolvers.Resolver{
							Dao:                  d,
							Search:               s,
							Checker:              ch,
							QueueMetricsClient:   qmc,
							QueueManager:         qm,
							TorrentMetricsClient: tm,
							Processor:            pr,
							BlockingManager:      bm,
							PeerRefresher:        p.PeerRefresher,
							SavedSearch:          ss,
							RssFeed:              rf,
							Prowlarr:             pw,
							Bittorrent:           bt,
							Auth:                 au,
						}, nil
					}),
				}
			},
		),
		// inject resolver dependencies avoiding a circular dependency:
		fx.Invoke(func(
			resolver lazy.Lazy[*resolvers.Resolver],
			workers worker.Registry,
		) {
			resolver.Decorate(func(r *resolvers.Resolver) (*resolvers.Resolver, error) {
				r.Workers = workers
				return r, nil
			})
		}),
	)
}

type Params struct {
	fx.In
	Search               lazy.Lazy[search.Search]
	Dao                  lazy.Lazy[*dao.Query]
	Checker              lazy.Lazy[health.Checker]
	QueueMetricsClient   lazy.Lazy[queuemetrics.Client]
	QueueManager         lazy.Lazy[manager.Manager]
	TorrentMetricsClient lazy.Lazy[torrentmetrics.Client]
	Processor            lazy.Lazy[processor.Processor]
	BlockingManager      lazy.Lazy[blocking.Manager]
	PeerRefresher        dhtcrawler.PeerRefresher
	SavedSearch          lazy.Lazy[savedsearch.Service]
	RssFeed              lazy.Lazy[rss.Service]
	Prowlarr             lazy.Lazy[prowlarr.Service]
	Bittorrent           lazy.Lazy[bittorrent.Service]
	Auth                 lazy.Lazy[auth.Service]
}

type Result struct {
	fx.Out
	Resolver lazy.Lazy[*resolvers.Resolver]
}
