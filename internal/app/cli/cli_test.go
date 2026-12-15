package cli

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type spyLifecycle struct {
	mu    sync.Mutex
	hooks []fx.Hook
}

func (s *spyLifecycle) Append(h fx.Hook) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hooks = append(s.hooks, h)
}

type spyShutdowner struct {
	mu    sync.Mutex
	calls chan []fx.ShutdownOption
}

func newSpyShutdowner() *spyShutdowner {
	return &spyShutdowner{
		calls: make(chan []fx.ShutdownOption, 4),
	}
}

func (s *spyShutdowner) Shutdown(opts ...fx.ShutdownOption) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls <- opts

	return nil
}

//nolint:paralleltest // urfave/cli/v2 mutates package-global HelpFlag during App.RunContext
func TestCLINew(t *testing.T) {
	t.Run("sorts commands, runs matching subcommand, and shuts down cleanly", func(t *testing.T) {
		lc := &spyLifecycle{}
		sh := newSpyShutdowner()
		ran := false

		res, err := New(Params{
			Args:       []string{"bitmagnet", "beta"},
			Lifecycle:  lc,
			Shutdowner: sh,
			Commands: []*cli.Command{
				{Name: "zeta"},
				{
					Name: "beta",
					Action: func(*cli.Context) error {
						ran = true
						return nil
					},
				},
				{Name: "alpha"},
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)

		require.Len(t, res.App.Commands, 4) // alpha, beta, zeta, help
		assert.Equal(t, "alpha", res.App.Commands[0].Name)
		assert.Equal(t, "beta", res.App.Commands[1].Name)

		require.Len(t, lc.hooks, 1)
		require.NoError(t, lc.hooks[0].OnStart(t.Context()))

		select {
		case opts := <-sh.calls:
			assert.Empty(t, opts)
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for shutdown call")
		}

		require.NoError(t, lc.hooks[0].OnStop(t.Context()))
		assert.True(t, ran)
	})

	t.Run("requests exit code 1 shutdown on command failure", func(t *testing.T) {
		lc := &spyLifecycle{}
		sh := newSpyShutdowner()

		_, err := New(Params{
			Args:       []string{"bitmagnet", "fail"},
			Lifecycle:  lc,
			Shutdowner: sh,
			Commands: []*cli.Command{
				{
					Name: "fail",
					Action: func(*cli.Context) error {
						return errors.New("boom")
					},
				},
			},
			Logger: zap.NewNop().Sugar(),
		})
		require.NoError(t, err)
		require.Len(t, lc.hooks, 1)
		require.NoError(t, lc.hooks[0].OnStart(t.Context()))

		var gotNonEmpty bool

		deadline := time.After(2 * time.Second)

		for !gotNonEmpty {
			select {
			case opts := <-sh.calls:
				if len(opts) > 0 {
					gotNonEmpty = true
				}
			case <-deadline:
				t.Fatal("timed out waiting for exit code 1 shutdown")
			}
		}

		stopCtx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		require.NoError(t, lc.hooks[0].OnStop(stopCtx))
	})
}
