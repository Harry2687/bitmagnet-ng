package devfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/app/cli"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/app/cli/args"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/migrations"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/postgres"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dev/app/cmd/gormcmd"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dev/app/cmd/migratecmd"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/logging/loggingfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/validation/validationfx"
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
