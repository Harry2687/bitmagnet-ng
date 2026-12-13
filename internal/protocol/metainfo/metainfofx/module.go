package metainfofx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/config/configfx"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol/metainfo/banning"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"metainfo",
		configfx.NewConfigModule[metainforequester.Config](
			"metainfo_requester",
			metainforequester.NewDefaultConfig(),
		),
		fx.Provide(
			metainforequester.New,
			banning.New,
		),
	)
}
