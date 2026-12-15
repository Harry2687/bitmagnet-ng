package queue

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRandIntAndCalculateBackoff(t *testing.T) {
	t.Parallel()

	for range 25 {
		v := RandInt(10)
		assert.GreaterOrEqual(t, v, 0)
		assert.Less(t, v, 10)
	}

	before := time.Now().UTC()
	backoff0 := CalculateBackoff(0)
	assert.GreaterOrEqual(t, backoff0.Sub(before), 15*time.Second)
	assert.LessOrEqual(t, backoff0.Sub(before), 18*time.Second)

	backoff2 := CalculateBackoff(2)
	// Base wait is 2^4 + 15 + 1 = 32s; max random jitter is 29*2 = 58s (total <= 90s).
	assert.GreaterOrEqual(t, backoff2.Sub(before), 31*time.Second)
	assert.LessOrEqual(t, backoff2.Sub(before), 95*time.Second)
}
