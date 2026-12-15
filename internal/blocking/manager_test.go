package blocking

import (
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
)

func TestManagerShouldFlush(t *testing.T) {
	t.Parallel()

	m := &manager{
		buffer:        make(map[protocol.ID]struct{}),
		maxBufferSize: 10,
		maxFlushWait:  time.Minute,
		lastFlushedAt: time.Now().Add(-10 * time.Minute),
	}

	// Empty buffer must never trigger a flush even when maxFlushWait has elapsed.
	assert.False(t, m.shouldFlush())

	m.buffer[protocol.ID{1}] = struct{}{}
	assert.True(t, m.shouldFlush())

	m.lastFlushedAt = time.Now()
	assert.False(t, m.shouldFlush())

	for i := range 10 {
		m.buffer[protocol.ID{byte(i + 2)}] = struct{}{}
	}

	assert.True(t, m.shouldFlush())
}
