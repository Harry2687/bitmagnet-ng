package handler

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandlerDefaultsAndCancellation(t *testing.T) {
	t.Parallel()

	require.NoError(t, Transient(nil))
	assert.False(t, IsTransient(nil))
	assert.False(t, IsTransient(errors.New("plain error")))

	defaultHandler := New("queue", func(context.Context, model.QueueJob) error {
		return nil
	})
	assert.Equal(t, runtime.NumCPU(), defaultHandler.Concurrency)
	assert.Equal(t, DefaultHandlerTimeout, defaultHandler.JobTimeout)
	assert.Equal(t, 30*time.Second, defaultHandler.CheckInterval)

	customHandler := New(
		"custom",
		func(ctx context.Context, _ model.QueueJob) error {
			<-ctx.Done()
			return ctx.Err()
		},
		Concurrency(4),
		JobTimeout(time.Second),
	)
	assert.Equal(t, 4, customHandler.Concurrency)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := Exec(ctx, customHandler, model.QueueJob{ID: "canceled-job"})
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, IsTransient(err))
}
