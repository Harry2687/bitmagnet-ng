package databasefx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/config/configfx"
	"github.com/Harry2687/bitmagnet-ng/internal/database"
	"github.com/Harry2687/bitmagnet-ng/internal/database/cache"
	"github.com/Harry2687/bitmagnet-ng/internal/database/dao"
	"github.com/Harry2687/bitmagnet-ng/internal/database/healthcheck"
	"github.com/Harry2687/bitmagnet-ng/internal/database/migrations"
	"github.com/Harry2687/bitmagnet-ng/internal/database/postgres"
	"github.com/Harry2687/bitmagnet-ng/internal/database/search"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"database",
		configfx.NewConfigModule[postgres.Config]("postgres", postgres.NewDefaultConfig()),
		configfx.NewConfigModule[cache.Config]("gorm_cache", cache.NewDefaultConfig()),
		fx.Provide(
			cache.NewInMemoryCacher,
			cache.NewPlugin,
			dao.New,
			database.New,
			healthcheck.New,
			migrations.New,
			postgres.New,
			search.New,
		),
		fx.Decorate(
			cache.NewDecorator,
		),
	)
}
