package workercmd

import (
	"bytes"
	"context"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

const (
	testAppName          = "bitmagnet"
	testWorkerSubcommand = "worker"
)

//nolint:paralleltest // urfave/cli/v2 mutates package-global HelpFlag during App.RunContext
func TestWorkerCommand(t *testing.T) {
	t.Run("lists sorted workers", func(t *testing.T) {
		reg, err := worker.NewRegistry(worker.RegistryParams{
			Workers: []worker.Worker{
				worker.NewWorker("queue_server", fx.Hook{}),
				worker.NewWorker("http_server", fx.Hook{}),
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)

		res, err := New(Params{Workers: reg.Registry})
		require.NoError(t, err)

		var out bytes.Buffer
		app := &cli.App{
			Writer:   &out,
			Commands: []*cli.Command{res.Command},
		}

		require.NoError(t, app.RunContext(t.Context(), []string{testAppName, testWorkerSubcommand, "list"}))
		assert.Equal(t, "http_server\nqueue_server\n", out.String())
	})

	t.Run("runs selected workers and stops them on context cancel", func(t *testing.T) {
		started := false
		stopped := false

		reg, err := worker.NewRegistry(worker.RegistryParams{
			Workers: []worker.Worker{
				worker.NewWorker("http_server", fx.Hook{
					OnStart: func(context.Context) error { started = true; return nil },
					OnStop:  func(context.Context) error { stopped = true; return nil },
				}),
				worker.NewWorker("queue_server", fx.Hook{}),
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)

		res, err := New(Params{Workers: reg.Registry})
		require.NoError(t, err)

		app := &cli.App{
			Commands: []*cli.Command{res.Command},
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		err = app.RunContext(ctx, []string{testAppName, testWorkerSubcommand, "run", "--keys=http_server"})
		require.NoError(t, err)
		assert.True(t, started)
		assert.True(t, stopped)
		assert.False(t, reg.Registry.Workers()[1].Enabled())
	})

	t.Run("errors on unknown worker key", func(t *testing.T) {
		reg, err := worker.NewRegistry(worker.RegistryParams{
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)

		res, err := New(Params{Workers: reg.Registry})
		require.NoError(t, err)

		app := &cli.App{
			Commands: []*cli.Command{res.Command},
		}

		err = app.RunContext(t.Context(), []string{testAppName, testWorkerSubcommand, "run", "--keys=bogus"})
		require.ErrorContains(t, err, "bogus")
	})
}
