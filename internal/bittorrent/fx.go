package bittorrent

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"go.uber.org/fx"
)

type ServiceParams struct {
	fx.In
	Config Config
	Dao    lazy.Lazy[*dao.Query]
}

type ServiceResult struct {
	fx.Out
	Service lazy.Lazy[Service]
}

func NewServiceProvider(p ServiceParams) ServiceResult {
	return ServiceResult{
		Service: lazy.New(func() (Service, error) {
			q, err := p.Dao.Get()
			if err != nil {
				return nil, err
			}

			return NewService(p.Config, daoNameLookup{dao: q}, nil), nil
		}),
	}
}

func NewFX() fx.Option {
	return fx.Module(
		"bittorrent",
		configfx.NewConfigModule[Config]("bittorrent", NewDefaultConfig()),
		fx.Provide(NewServiceProvider),
	)
}
