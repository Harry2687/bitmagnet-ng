package blockingfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"blocking",
		fx.Provide(
			blocking.New,
		),
	)
}
