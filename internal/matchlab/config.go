package matchlab

import (
	"strings"
	"time"
)

const (
	defaultBaseURL               = "https://api.matchlab.io"
	defaultTimeout               = 10 * time.Second
	maxTimeout                   = 60 * time.Second
	defaultRateLimit             = 250 * time.Millisecond
	defaultRateLimitBurst        = 3
	defaultMaxConcurrentRequests = 2
	defaultCacheSize             = 5000
	defaultCacheTTL              = 15 * time.Minute
	defaultMaxBodyBytes          = 256 * 1024
)

type Config struct {
	Enabled               bool
	BaseURL               string
	APIKey                string
	Timeout               time.Duration
	RateLimit             time.Duration
	RateLimitBurst        int
	MaxConcurrentRequests int
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:               false,
		BaseURL:               defaultBaseURL,
		Timeout:               defaultTimeout,
		RateLimit:             defaultRateLimit,
		RateLimitBurst:        defaultRateLimitBurst,
		MaxConcurrentRequests: defaultMaxConcurrentRequests,
	}
}

func (c Config) IsConfigured() bool {
	return c.Enabled && strings.TrimSpace(c.BaseURL) != ""
}

func normalizeConfig(cfg Config) Config {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = defaultBaseURL
	}

	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}

	if cfg.Timeout > maxTimeout {
		cfg.Timeout = maxTimeout
	}

	if cfg.RateLimit <= 0 {
		cfg.RateLimit = defaultRateLimit
	}

	if cfg.RateLimitBurst <= 0 {
		cfg.RateLimitBurst = defaultRateLimitBurst
	}

	if cfg.MaxConcurrentRequests <= 0 {
		cfg.MaxConcurrentRequests = defaultMaxConcurrentRequests
	}

	return cfg
}
