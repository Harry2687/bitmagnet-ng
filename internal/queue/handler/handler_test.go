package handler

import (
	"context"
	"testing"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/model"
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
