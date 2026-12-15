package classifierfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"workflow",
		configfx.NewConfigModule[classifier.Config]("classifier", classifier.NewDefaultConfig()),
		fx.Provide(
			classifier.New,
		),
	)
}
