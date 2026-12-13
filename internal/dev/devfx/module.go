package devfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/app/cli"
	"github.com/Harry2687/bitmagnet-ng/internal/app/cli/args"
	"github.com/Harry2687/bitmagnet-ng/internal/config/configfx"
	"github.com/Harry2687/bitmagnet-ng/internal/database"
	"github.com/Harry2687/bitmagnet-ng/internal/database/migrations"
	"github.com/Harry2687/bitmagnet-ng/internal/database/postgres"
	"github.com/Harry2687/bitmagnet-ng/internal/dev/app/cmd/gormcmd"
	"github.com/Harry2687/bitmagnet-ng/internal/dev/app/cmd/migratecmd"
	"github.com/Harry2687/bitmagnet-ng/internal/logging/loggingfx"
	"github.com/Harry2687/bitmagnet-ng/internal/validation/validationfx"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"dev",
		configfx.NewConfigModule[postgres.Config]("postgres", postgres.NewDefaultConfig()),
		configfx.New(),
		loggingfx.New(),
		validationfx.New(),
		fx.Provide(args.New),
		fx.Provide(cli.New),
		fx.Provide(database.New),
		fx.Provide(migrations.New),
		fx.Provide(postgres.New),
		fx.Provide(gormcmd.New),
		fx.Provide(migratecmd.New),
	)
}
