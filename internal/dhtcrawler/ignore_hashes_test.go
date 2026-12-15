package dhtcrawler

import (
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
)

func TestIgnoreHashesRotatingBloomFilter(t *testing.T) {
	t.Parallel()

	t.Run("rotates by capacity and expires after two generations", func(t *testing.T) {
		t.Parallel()

		ih := newIgnoreHashes(3, 0.001, 0)
		h1 := protocol.ID{1}
		h2 := protocol.ID{2}
		h3 := protocol.ID{3}
		h4 := protocol.ID{4}
		h5 := protocol.ID{5}
		h6 := protocol.ID{6}

		assert.False(t, ih.testAndAdd(h1))
		assert.True(t, ih.testAndAdd(h1))
		assert.False(t, ih.testAndAdd(h2))
		assert.False(t, ih.testAndAdd(h3))

		// Adding h4 triggers generation 1 -> 2 rotation; h1..h3 remain in previous.
		assert.False(t, ih.testAndAdd(h4))
		assert.True(t, ih.testAndAdd(h2)) // promoted to current
		assert.False(t, ih.testAndAdd(h5))

		// Adding h6 rotates generation 2 -> 3: h1 (not promoted) expires, h2 (promoted) stays in previous.
		assert.False(t, ih.testAndAdd(h6))
		assert.False(t, ih.testAndAdd(h1))
		assert.True(t, ih.testAndAdd(h2))
	})

	t.Run("rotates by time interval", func(t *testing.T) {
		t.Parallel()

		currentTime := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
		ih := newIgnoreHashes(1000, 0.001, time.Hour)
		ih.now = func() time.Time { return currentTime }
		ih.rotatedAt = currentTime

		h1 := protocol.ID{0xAA}
		h2 := protocol.ID{0xBB}

		assert.False(t, ih.testAndAdd(h1))
		assert.True(t, ih.testAndAdd(h1))

		// Advance past 1 rotation interval -> h1 moves to previous (still remembered).
		currentTime = currentTime.Add(time.Hour + time.Second)

		assert.False(t, ih.testAndAdd(h2))

		// Advance past a second rotation interval without touching h1 -> h1 expires.
		currentTime = currentTime.Add(time.Hour + time.Second)

		assert.False(t, ih.testAndAdd(h1))
	})
}
