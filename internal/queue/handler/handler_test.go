package handler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExec_CancelsHandlerContextOnTimeout(t *testing.T) {
	t.Parallel()

	canceled := make(chan struct{})
	h := New(
		"test",
		func(ctx context.Context, _ model.QueueJob) error {
			<-ctx.Done()
			close(canceled)

			return ctx.Err()
		},
		JobTimeout(30*time.Millisecond),
	)

	err := Exec(t.Context(), h, model.QueueJob{ID: "job-1"})
	require.ErrorIs(t, err, context.DeadlineExceeded)

	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("expected handler context to be canceled when job timed out")
	}
}

func TestExec_RecoversPanic(t *testing.T) {
	t.Parallel()

	h := New(
		"test",
		func(context.Context, model.QueueJob) error {
			panic("boom")
		},
		JobTimeout(time.Second),
	)

	err := Exec(t.Context(), h, model.QueueJob{ID: "job-2"})
	require.ErrorContains(t, err, "panic")
}

func TestExec_TransientErrorsAndTimeouts(t *testing.T) {
	t.Parallel()

	t.Run("preserves transient marker from handler error", func(t *testing.T) {
		t.Parallel()

		sentinel := errors.New("no peers")
		h := New(
			"fetch_metadata",
			func(context.Context, model.QueueJob) error {
				return Transient(sentinel)
			},
			JobTimeout(time.Second),
		)

		err := Exec(t.Context(), h, model.QueueJob{ID: "job-3"})
		require.ErrorIs(t, err, sentinel)
		assert.True(t, IsTransient(err))
	})

	t.Run("marks timeout transient when TransientTimeouts option is set", func(t *testing.T) {
		t.Parallel()

		h := New(
			"fetch_metadata",
			func(ctx context.Context, _ model.QueueJob) error {
				<-ctx.Done()
				return ctx.Err()
			},
			JobTimeout(20*time.Millisecond),
			TransientTimeouts(),
		)

		err := Exec(t.Context(), h, model.QueueJob{ID: "job-4"})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.True(t, IsTransient(err))
	})
}
