package app

import (
	"github.com/Harry2687/bitmagnet-ng/internal/app/appfx"
	"github.com/Harry2687/bitmagnet-ng/internal/app/cli/hooks"
	"github.com/Harry2687/bitmagnet-ng/internal/logging/loggingfx"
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
