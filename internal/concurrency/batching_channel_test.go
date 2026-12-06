package concurrency

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBatchingChannelFlushAndClose(t *testing.T) {
	t.Parallel()

	ch := NewBatchingChannel[int](10, 3, time.Hour)

	for i := 1; i <= 3; i++ {
		ch.In() <- i
	}

	select {
	case batch := <-ch.Out():
		assert.Equal(t, []int{1, 2, 3}, batch)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for size-triggered batch")
	}

	// Send partial batch and close: must flush remainder and close Out without spinning.
	ch.In() <- 4
	ch.In() <- 5
	close(ch.In())

	select {
	case batch, ok := <-ch.Out():
		require.True(t, ok)
		assert.Equal(t, []int{4, 5}, batch)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for close flush")
	}

	select {
	case _, ok := <-ch.Out():
		assert.False(t, ok)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Out channel to close")
	}
}
