package tmdbhealthcheck

import (
	"time"

	"github.com/Harry2687/bitmagnet-ng/internal/health"
	"github.com/Harry2687/bitmagnet-ng/internal/lazy"
	"github.com/Harry2687/bitmagnet-ng/internal/tmdb"
	"go.uber.org/fx"
)

type Params struct {
	fx.In
	Config tmdb.Config
	Client lazy.Lazy[tmdb.Client]
}

type Result struct {
	fx.Out
	Option health.CheckerOption `group:"health_check_options"`
}

func New(p Params) Result {
	return Result{
		Option: health.WithPeriodicCheck(
			time.Minute*5,
			0,
			NewCheck(p.Config.Enabled, p.Client),
		),
	}
}
