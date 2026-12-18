package batcher

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBatcher_CoalescesAndFlushesOnSizeAndTimer(t *testing.T) {
	t.Parallel()

	t.Run("flushes full batch immediately", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		b := New(Config{
			BatchSize:             4,
			MaxBatchWait:          500 * time.Millisecond,
			MaxConcurrentRequests: 2,
			Timeout:               time.Second,
		}, func(_ context.Context, inputs []int) ([]int, error) {
			calls.Add(1)

			outs := make([]int, len(inputs))
			for i, v := range inputs {
				outs[i] = v * 2
			}

			return outs, nil
		})

		var wg sync.WaitGroup

		results := make([]int, 4)
		errs := make([]error, 4)

		for i := range 4 {
			wg.Add(1)

			go func(idx int) {
				defer wg.Done()

				results[idx], errs[idx] = b.Execute(t.Context(), idx+1)
			}(i)
		}

		wg.Wait()

		assert.Equal(t, int32(1), calls.Load())

		for i := range 4 {
			require.NoError(t, errs[i])
			assert.Equal(t, (i+1)*2, results[i])
		}
	})

	t.Run("flushes partial batch on timer", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		b := New(Config{
			BatchSize:    8,
			MaxBatchWait: 20 * time.Millisecond,
			Timeout:      time.Second,
		}, func(_ context.Context, inputs []string) ([]string, error) {
			calls.Add(1)

			outs := make([]string, len(inputs))
			for i, s := range inputs {
				outs[i] = "ok:" + s
			}

			return outs, nil
		})

		out, err := b.Execute(t.Context(), "single")
		require.NoError(t, err)
		assert.Equal(t, "ok:single", out)
		assert.Equal(t, int32(1), calls.Load())
	})
}

func TestBatcher_SingleModeErrorsAndCancellation(t *testing.T) {
	t.Parallel()

	t.Run("batch size 1 executes directly and propagates errors", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("boom")
		b := New(Config{
			BatchSize: 1,
		}, func(_ context.Context, _ []string) ([]string, error) {
			return nil, expectedErr
		})

		_, err := b.Execute(t.Context(), "x")
		require.ErrorIs(t, err, expectedErr)
	})

	t.Run("caller cancellation unblocks Execute", func(t *testing.T) {
		t.Parallel()

		started := make(chan struct{})
		release := make(chan struct{})

		b := New(Config{
			BatchSize:    2,
			MaxBatchWait: 10 * time.Millisecond,
			Timeout:      time.Second,
		}, func(_ context.Context, inputs []string) ([]string, error) {
			close(started)
			<-release

			return inputs, nil
		})

		ctx, cancel := context.WithCancel(t.Context())

		errCh := make(chan error, 1)

		go func() {
			_, err := b.Execute(ctx, "slow")
			errCh <- err
		}()

		<-started
		cancel()

		err := <-errCh
		require.ErrorIs(t, err, context.Canceled)
		close(release)
	})

	t.Run("enforces rate limit when configured", func(t *testing.T) {
		t.Parallel()

		b := New(Config{
			BatchSize:      1,
			RateLimit:      25 * time.Millisecond,
			RateLimitBurst: 1,
		}, func(_ context.Context, inputs []int) ([]int, error) {
			return inputs, nil
		})

		start := time.Now()
		_, err := b.Execute(t.Context(), 1)
		require.NoError(t, err)
		_, err = b.Execute(t.Context(), 2)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, time.Since(start), 20*time.Millisecond)
	})
}
