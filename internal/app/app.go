package app

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/app/appfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/app/cli/hooks"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/logging/loggingfx"
	"github.com/urfave/cli/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func New() *fx.App {
	return fx.New(
		appfx.New(),
		loggingfx.WithLogger(),
		fx.Invoke(func(
			logger *zap.SugaredLogger,
			_ hooks.AttachedHooks,
			_ *cli.App,
		) {
			logger.Debug("app invoked")
		}),
	)
}
