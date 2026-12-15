package worker

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *eventLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]string(nil), l.events...)
}

func TestRegistryLifecycleAndEnableDisable(t *testing.T) {
	t.Parallel()

	t.Run("lists workers sorted and handles enable disable errors", func(t *testing.T) {
		t.Parallel()

		res, err := NewRegistry(RegistryParams{
			Workers: []Worker{
				NewWorker("queue_server", fx.Hook{}),
				NewWorker("alpha", fx.Hook{}),
				NewWorker("http_server", fx.Hook{}),
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)

		workers := res.Registry.Workers()
		require.Len(t, workers, 3)
		assert.Equal(t, "alpha", workers[0].Key())
		assert.Equal(t, "http_server", workers[1].Key())
		assert.Equal(t, "queue_server", workers[2].Key())

		require.NoError(t, res.Registry.Enable("alpha", "http_server"))
		assert.True(t, workers[0].Enabled())
		assert.True(t, workers[1].Enabled())
		assert.False(t, workers[2].Enabled())

		require.NoError(t, res.Registry.Disable("alpha"))
		assert.False(t, workers[0].Enabled())

		res.Registry.EnableAll()

		for _, w := range workers {
			assert.True(t, w.Enabled())
		}

		res.Registry.DisableAll()

		for _, w := range workers {
			assert.False(t, w.Enabled())
		}

		require.Error(t, res.Registry.Enable("missing"))
		require.Error(t, res.Registry.Disable("missing"))
		require.ErrorIs(t, res.Registry.Start(t.Context()), ErrNoWorkersEnabled)
	})

	t.Run("rolls back started workers in reverse order on start failure", func(t *testing.T) {
		t.Parallel()

		log := &eventLog{}
		startErr := errors.New("bind failed")

		res, err := NewRegistry(RegistryParams{
			Workers: []Worker{
				NewWorker("alpha", fx.Hook{
					OnStart: func(context.Context) error { log.add("start:alpha"); return nil },
					OnStop:  func(context.Context) error { log.add("stop:alpha"); return nil },
				}),
				NewWorker("beta", fx.Hook{
					OnStart: func(context.Context) error { log.add("start:beta"); return nil },
					OnStop:  func(context.Context) error { log.add("stop:beta"); return nil },
				}),
				NewWorker("gamma", fx.Hook{
					OnStart: func(context.Context) error {
						log.add("start:gamma")
						return startErr
					},
					OnStop: func(context.Context) error { log.add("stop:gamma"); return nil },
				}),
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)
		res.Registry.EnableAll()

		err = res.Registry.Start(t.Context())
		require.ErrorIs(t, err, startErr)
		assert.Equal(
			t,
			[]string{"start:alpha", "start:beta", "start:gamma", "stop:beta", "stop:alpha"},
			log.snapshot(),
		)

		for _, w := range res.Registry.Workers() {
			assert.False(t, w.Started())
		}
	})

	t.Run("stops workers in priority order and continues past stop errors", func(t *testing.T) {
		t.Parallel()

		log := &eventLog{}

		res, err := NewRegistry(RegistryParams{
			Workers: []Worker{
				NewWorker("queue_server", fx.Hook{
					OnStart: func(context.Context) error { return nil },
					OnStop:  func(context.Context) error { log.add("stop:queue_server"); return nil },
				}),
				NewWorker("dht_crawler", fx.Hook{
					OnStart: func(context.Context) error { return nil },
					OnStop: func(context.Context) error {
						log.add("stop:dht_crawler")
						return errors.New("transient stop error")
					},
				}),
				NewWorker("rss_poller", fx.Hook{
					OnStart: func(context.Context) error { return nil },
					OnStop:  func(context.Context) error { log.add("stop:rss_poller"); return nil },
				}),
				NewWorker("custom_worker", fx.Hook{
					OnStart: func(context.Context) error { return nil },
					OnStop:  func(context.Context) error { log.add("stop:custom_worker"); return nil },
				}),
				NewWorker("http_server", fx.Hook{
					OnStart: func(context.Context) error { return nil },
					OnStop:  func(context.Context) error { log.add("stop:http_server"); return nil },
				}),
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)
		res.Registry.EnableAll()
		require.NoError(t, res.Registry.Start(t.Context()))

		// Starting a second time must fail fast because workers are already started.
		require.ErrorContains(t, res.Registry.Start(t.Context()), "already started")

		require.NoError(t, res.Registry.Stop(t.Context()))
		assert.Equal(
			t,
			[]string{
				"stop:http_server",
				"stop:rss_poller",
				"stop:dht_crawler",
				"stop:custom_worker",
				"stop:queue_server",
			},
			log.snapshot(),
		)
	})

	t.Run("applies decorators and rejects unknown decorator target", func(t *testing.T) {
		t.Parallel()

		log := &eventLog{}

		res, err := NewRegistry(RegistryParams{
			Workers: []Worker{
				NewWorker("http_server", fx.Hook{
					OnStart: func(context.Context) error { log.add("inner:start"); return nil },
				}),
			},
			Decorators: []Decorator{
				{
					Key: "http_server",
					Decorate: func(inner fx.Hook) fx.Hook {
						return fx.Hook{
							OnStart: func(ctx context.Context) error {
								log.add("decorator:before")
								return inner.OnStart(ctx)
							},
						}
					},
				},
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)
		res.Registry.EnableAll()
		require.NoError(t, res.Registry.Start(t.Context()))
		assert.Equal(t, []string{"decorator:before", "inner:start"}, log.snapshot())

		_, err = NewRegistry(RegistryParams{
			Decorators: []Decorator{{Key: "nonexistent"}},
			Logger:     zap.NewNop().Sugar(),
		})
		require.ErrorContains(t, err, "nonexistent")
	})
}
