package queuefx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/queue/manager"
	"github.com/Harry2687/bitmagnet-ng/internal/queue/prometheus"
	"github.com/Harry2687/bitmagnet-ng/internal/queue/server"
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
