package savedsearchfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch/httpserver"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"savedsearch",
		fx.Provide(
			func(
				lazyDao lazy.Lazy[*dao.Query],
				lazySearch lazy.Lazy[search.Search],
			) lazy.Lazy[savedsearch.Service] {
				return lazy.New[savedsearch.Service](func() (savedsearch.Service, error) {
					q, err := lazyDao.Get()
					if err != nil {
						return nil, err
					}

					s, err := lazySearch.Get()
					if err != nil {
						return nil, err
					}

					return savedsearch.NewService(q, s), nil
				})
			},
			fx.Annotate(
				httpserver.New,
				fx.ResultTags(`group:"http_server_options"`),
			),
		),
	)
}
