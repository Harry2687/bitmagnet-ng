package processorfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/config/configfx"
	"github.com/Harry2687/bitmagnet-ng/internal/processor"
	batchqueue "github.com/Harry2687/bitmagnet-ng/internal/processor/batch/queue"
	processorqueue "github.com/Harry2687/bitmagnet-ng/internal/processor/queue"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"processor",
		configfx.NewConfigModule[processor.Config]("processor", processor.NewDefaultConfig()),
		fx.Provide(
			processor.New,
			processorqueue.New,
			batchqueue.New,
		),
	)
}
