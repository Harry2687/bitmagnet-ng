package theporndb

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"go.uber.org/fx"
)

type Params struct {
	fx.In
	Config Config
}

type Result struct {
	fx.Out
	Client lazy.Lazy[Client]
}

func New(params Params) Result {
	return Result{
		Client: lazy.New(func() (Client, error) {
			return NewClient(params.Config, nil), nil
		}),
	}
}

func NewFX() fx.Option {
	return fx.Module(
		"theporndb",
		configfx.NewConfigModule[Config]("theporndb", NewDefaultConfig()),
		fx.Provide(New),
	)
}
