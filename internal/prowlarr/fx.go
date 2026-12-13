package prowlarr

import (
	"github.com/bitmagnet-io/bitmagnet/internal/config/configfx"
	"github.com/bitmagnet-io/bitmagnet/internal/importer"
	"github.com/bitmagnet-io/bitmagnet/internal/lazy"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ServiceParams struct {
	fx.In
	Config   Config
	DB       lazy.Lazy[*gorm.DB]
	Importer lazy.Lazy[importer.Importer]
	Logger   *zap.SugaredLogger
}

type ServiceResult struct {
	fx.Out
	Service lazy.Lazy[Service]
}

func NewServiceProvider(p ServiceParams) ServiceResult {
	return ServiceResult{
		Service: lazy.New(func() (Service, error) {
			db, err := p.DB.Get()
			if err != nil {
				return nil, err
			}

			imp, err := p.Importer.Get()
			if err != nil {
				return nil, err
			}

			return NewService(p.Config, NewStore(db), imp, nil, p.Logger), nil
		}),
	}
}

func NewFX() fx.Option {
	return fx.Module(
		"prowlarr",
		configfx.NewConfigModule[Config]("prowlarr", NewDefaultConfig()),
		fx.Provide(
			NewServiceProvider,
			NewWorker,
		),
	)
}
