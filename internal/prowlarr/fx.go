package prowlarr

import (
	"context"
	"sync"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ServiceParams struct {
	fx.In
	Lifecycle fx.Lifecycle
	Config    Config
	DB        lazy.Lazy[*gorm.DB]
	Importer  lazy.Lazy[importer.Importer]
	Logger    *zap.SugaredLogger
}

type ServiceResult struct {
	fx.Out
	Service lazy.Lazy[Service]
}

func NewServiceProvider(p ServiceParams) ServiceResult {
	var (
		mu      sync.Mutex
		created Service
	)

	p.Lifecycle.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			mu.Lock()
			svc := created
			mu.Unlock()

			if svc != nil {
				svc.Close()
			}

			return nil
		},
	})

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

			svc := NewService(p.Config, NewStore(db), imp, nil, p.Logger)

			mu.Lock()
			created = svc
			mu.Unlock()

			return svc, nil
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
