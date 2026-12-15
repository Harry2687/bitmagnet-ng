package server

import (
	"context"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/handler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	Query lazy.Lazy[*dao.Query]
	// PgxPool  lazy.Lazy[*pgxpool.Pool]
	Handlers []lazy.Lazy[handler.Handler] `group:"queue_handlers"`
	Logger   *zap.SugaredLogger

	PgxPoolWait *sync.WaitGroup `name:"pgx_pool_wait" optional:"true"`
}

type Result struct {
	fx.Out
	Worker worker.Worker `group:"workers"`
}

func New(p Params) Result {
	var srv *server

	return Result{
		Worker: worker.NewWorker(
			"queue_server",
			fx.Hook{
				OnStart: func(context.Context) error {
					query, err := p.Query.Get()
					if err != nil {
						return err
					}
					handlers := make([]handler.Handler, 0, len(p.Handlers))
					for _, lh := range p.Handlers {
						h, err := lh.Get()
						if err != nil {
							return err
						}
						handlers = append(handlers, h)
					}
					if p.PgxPoolWait != nil {
						p.PgxPoolWait.Add(1)
					}
					srv = &server{
						stopped:     make(chan struct{}),
						query:       query,
						handlers:    handlers,
						gcInterval:  time.Minute * 10,
						pgxPoolWait: p.PgxPoolWait,
						logger:      p.Logger.Named("queue"),
					}
					// todo: Fix!
					//nolint:contextcheck
					return srv.Start(context.Background())
				},
				OnStop: func(ctx context.Context) error {
					if srv == nil {
						return nil
					}

					return srv.Stop(ctx)
				},
			},
		),
	}
}
