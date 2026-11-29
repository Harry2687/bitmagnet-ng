package server

import (
	"net/netip"
	"time"
)

type Config struct {
	Addr         string
	Port         uint16
	QueryTimeout time.Duration
	RateLimit    RateLimitConfig
}

type RateLimitConfig struct {
	WindowSize time.Duration
	Burst      int
	Size       int
	TTL        time.Duration
}

func NewDefaultConfig() Config {
	return Config{
		Addr:         "0.0.0.0",
		Port:         3334,
		QueryTimeout: time.Second * 4,
		RateLimit: RateLimitConfig{
			WindowSize: time.Second,
			Burst:      4,
			Size:       1000,
			TTL:        time.Second * 20,
		},
	}
}

func (c Config) normalizedRateLimit() RateLimitConfig {
	defaults := NewDefaultConfig().RateLimit
	rl := c.RateLimit

	if rl.WindowSize <= 0 {
		rl.WindowSize = defaults.WindowSize
	}

	if rl.Burst <= 0 {
		rl.Burst = defaults.Burst
	}

	if rl.Size <= 0 {
		rl.Size = defaults.Size
	}

	if rl.TTL <= 0 {
		rl.TTL = defaults.TTL
	}

	return rl
}

func (c Config) ListenAddr() (netip.Addr, error) {
	if c.Addr == "" {
		return netip.IPv4Unspecified(), nil
	}

	addr, err := netip.ParseAddr(c.Addr)
	if err != nil {
		return netip.Addr{}, err
	}

	return addr.Unmap(), nil
}
