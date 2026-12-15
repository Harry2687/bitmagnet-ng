package queuefx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/manager"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/prometheus"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/server"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"queue",
		fx.Provide(
			server.New,
			manager.New,
			prometheus.New,
		),
	)
}
