package llm

import (
	"strings"
	"time"
)

const (
	defaultBaseURL               = "http://localhost:11434/v1"
	defaultModel                 = "llama3.2"
	defaultTimeout               = 30 * time.Second
	maxTimeout                   = 120 * time.Second
	defaultRateLimit             = 500 * time.Millisecond
	defaultRateLimitBurst        = 2
	defaultMaxConcurrentRequests = 2
	defaultBatchSize             = 8
	defaultMaxBatchWait          = 250 * time.Millisecond
	defaultMinConfidence         = 0.7
	defaultMaxBodyBytes          = 512 * 1024
	defaultMaxPromptFiles        = 15
	defaultMaxPromptFileBytes    = 2048
)

type Config struct {
	Enabled               bool
	BaseURL               string
	APIKey                string
	Model                 string
	Timeout               time.Duration
	RateLimit             time.Duration
	RateLimitBurst        int
	MaxConcurrentRequests int
	BatchSize             int
	MaxBatchWait          time.Duration
	MinConfidence         float64
	MaxBodyBytes          int64
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:               false,
		BaseURL:               defaultBaseURL,
		Model:                 defaultModel,
		Timeout:               defaultTimeout,
		RateLimit:             defaultRateLimit,
		RateLimitBurst:        defaultRateLimitBurst,
		MaxConcurrentRequests: defaultMaxConcurrentRequests,
		BatchSize:             defaultBatchSize,
		MaxBatchWait:          defaultMaxBatchWait,
		MinConfidence:         defaultMinConfidence,
		MaxBodyBytes:          defaultMaxBodyBytes,
	}
}

func normalizeConfig(cfg Config) Config {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = defaultBaseURL
	}

	if strings.TrimSpace(cfg.Model) == "" {
		cfg.Model = defaultModel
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

	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultBatchSize
	}

	if cfg.MaxBatchWait <= 0 {
		cfg.MaxBatchWait = defaultMaxBatchWait
	}

	if cfg.MinConfidence <= 0 || cfg.MinConfidence > 1 {
		cfg.MinConfidence = defaultMinConfidence
	}

	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = defaultMaxBodyBytes
	}

	return cfg
}
