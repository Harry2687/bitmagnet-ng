package metricsfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/metrics/queuemetrics"
	"github.com/Harry2687/bitmagnet-ng/internal/metrics/torrentmetrics"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"queue",
		fx.Provide(
			queuemetrics.New,
			torrentmetrics.New,
		),
	)
}
