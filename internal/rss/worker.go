package rss

import (
	"context"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type WorkerParams struct {
	fx.In
	Config  Config
	Service lazy.Lazy[Service]
	Logger  *zap.SugaredLogger
}

type WorkerResult struct {
	fx.Out
	Worker worker.Worker `group:"workers"`
}

func NewWorker(params WorkerParams) WorkerResult {
	cfg := params.Config.normalized()

	var (
		mu     sync.Mutex
		cancel context.CancelFunc
		wg     sync.WaitGroup
	)

	return WorkerResult{
		Worker: worker.NewWorker(
			"rss_poller",
			fx.Hook{
				OnStart: func(startCtx context.Context) error {
					if !cfg.Enabled {
						params.Logger.Info("RSS feed poller worker disabled by configuration")
						return nil
					}

					svc, err := params.Service.Get()
					if err != nil {
						return err
					}

					runCtx, runCancel := context.WithCancel(context.WithoutCancel(startCtx))

					mu.Lock()
					cancel = runCancel
					wg.Add(1)
					mu.Unlock()

					go func() {
						defer wg.Done()

						ticker := time.NewTicker(cfg.TickInterval)
						defer ticker.Stop()

						if pollErr := svc.PollDue(
							runCtx,
						); pollErr != nil &&
							runCtx.Err() == nil {
							params.Logger.Warnw(
								"RSS initial poll pass failed",
								"error",
								pollErr,
							)
						}

						for {
							select {
							case <-runCtx.Done():
								return
							case <-ticker.C:
								if pollErr := svc.PollDue(
									runCtx,
								); pollErr != nil &&
									runCtx.Err() == nil {
									params.Logger.Warnw(
										"RSS scheduled poll pass failed",
										"error",
										pollErr,
									)
								}
							}
						}
					}()

					return nil
				},
				OnStop: func(_ context.Context) error {
					mu.Lock()
					c := cancel
					cancel = nil
					mu.Unlock()

					if c != nil {
						c()
					}

					wg.Wait()

					return nil
				},
			},
		),
	}
}
