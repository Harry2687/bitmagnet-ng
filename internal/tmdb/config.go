package tmdb

import "time"

type Config struct {
	Enabled               bool
	BaseURL               string
	APIKey                string
	Language              string
	RateLimit             time.Duration
	RateLimitBurst        int
	MaxConcurrentRequests int
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:               true,
		BaseURL:               "https://api.themoviedb.org/3",
		APIKey:                defaultTmdbAPIKey,
		RateLimit:             defaultRateLimit,
		RateLimitBurst:        defaultRateLimitBurst,
		MaxConcurrentRequests: defaultMaxConcurrentRequests,
	}
}

const (
	defaultTmdbAPIKey            = "9c6689fa83ae6814fbfb200d70bba3a8"
	defaultRateLimit             = time.Second / 20
	defaultRateLimitBurst        = 5
	defaultMaxConcurrentRequests = 2
)
