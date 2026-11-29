package responder

import (
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/time/rate"
)

func TestConfigNormalized(t *testing.T) {
	t.Parallel()

	defaults := NewDefaultConfig()
	assert.Equal(t, defaults, (Config{}).normalized())

	custom := Config{
		OverallRateLimit: 100,
		OverallBurst:     40,
		PerIPWindowSize:  500 * time.Millisecond,
		PerIPBurst:       20,
		PerIPSize:        2000,
		PerIPTTL:         time.Minute,
	}
	assert.Equal(t, custom, custom.normalized())
}

func TestLimiter_EnforcesPerIPAndOverallBurst(t *testing.T) {
	t.Parallel()

	l := NewLimiter(rate.Limit(1), 3, rate.Every(time.Hour), 2, 100, time.Minute)
	ip1 := netip.MustParseAddr("192.0.2.1")
	ip2 := netip.MustParseAddr("192.0.2.2")

	// ip1 gets 2 requests (per-IP burst = 2), 3rd is denied by per-IP limiter.
	assert.True(t, l.Allow(ip1))
	assert.True(t, l.Allow(ip1))
	assert.False(t, l.Allow(ip1))

	// ip2 gets 1 request (overall burst = 3 remaining = 1), 2nd is denied by overall limiter.
	assert.True(t, l.Allow(ip2))
	assert.False(t, l.Allow(ip2))
}
