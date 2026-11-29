package server

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNormalizedRateLimit(t *testing.T) {
	t.Parallel()

	defaults := NewDefaultConfig().RateLimit
	assert.Equal(t, RateLimitConfig{
		WindowSize: time.Second,
		Burst:      4,
		Size:       1000,
		TTL:        20 * time.Second,
	}, defaults)

	assert.Equal(t, defaults, (Config{}).normalizedRateLimit())

	custom := RateLimitConfig{
		WindowSize: 500 * time.Millisecond,
		Burst:      20,
		Size:       2000,
		TTL:        time.Minute,
	}
	assert.Equal(t, custom, (Config{RateLimit: custom}).normalizedRateLimit())
}
