package tmdbfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/tmdbhealthcheck"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"tmdb",
		configfx.NewConfigModule[tmdb.Config]("tmdb", tmdb.NewDefaultConfig()),
		fx.Provide(
			tmdb.New,
			tmdbhealthcheck.New,
		),
	)
}
