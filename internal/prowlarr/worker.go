package prowlarr

import (
	"context"
	"errors"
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
			"prowlarr_crawler",
			fx.Hook{
				OnStart: func(startCtx context.Context) error {
					if !cfg.Enabled || !cfg.IsConfigured() {
						params.Logger.Info(
							"Prowlarr crawler worker inactive (prowlarr.enabled or URL/API key not configured)",
						)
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

						ticker := time.NewTicker(cfg.PollInterval)
						defer ticker.Stop()

						runSync := func() {
							res, syncErr := svc.SyncAll(runCtx)
							if errors.Is(syncErr, ErrSyncAlreadyRunning) {
								params.Logger.Debug(
									"skipping scheduled Prowlarr sync; sync already in progress",
								)
								return
							}

							if syncErr != nil && runCtx.Err() == nil {
								params.Logger.Warnw(
									"Prowlarr crawler sync failed",
									"error",
									syncErr,
								)
								return
							}

							params.Logger.Infow(
								"Prowlarr crawler sync complete",
								"indexersSynced", res.IndexersSynced,
								"indexersFailed", res.IndexersFailed,
								"itemsFound", res.ItemsFound,
								"imported", res.Imported,
							)
						}

						runSync()

						for {
							select {
							case <-runCtx.Done():
								return
							case <-ticker.C:
								runSync()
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
