package telemetryfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/telemetry/httpserver"
	"github.com/Harry2687/bitmagnet-ng/internal/telemetry/prometheus"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"telemetry",
		fx.Provide(
			httpserver.New,
			prometheus.New,
		),
	)
}
