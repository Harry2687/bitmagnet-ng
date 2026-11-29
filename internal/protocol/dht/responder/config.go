package responder

import "time"

type Config struct {
	OverallRateLimit int
	OverallBurst     int
	PerIPWindowSize  time.Duration
	PerIPBurst       int
	PerIPSize        int
	PerIPTTL         time.Duration
}

func NewDefaultConfig() Config {
	return Config{
		OverallRateLimit: 50,
		OverallBurst:     20,
		PerIPWindowSize:  time.Second,
		PerIPBurst:       10,
		PerIPSize:        1000,
		PerIPTTL:         time.Second * 20,
	}
}

func (c Config) normalized() Config {
	defaults := NewDefaultConfig()

	if c.OverallRateLimit <= 0 {
		c.OverallRateLimit = defaults.OverallRateLimit
	}

	if c.OverallBurst <= 0 {
		c.OverallBurst = defaults.OverallBurst
	}

	if c.PerIPWindowSize <= 0 {
		c.PerIPWindowSize = defaults.PerIPWindowSize
	}

	if c.PerIPBurst <= 0 {
		c.PerIPBurst = defaults.PerIPBurst
	}

	if c.PerIPSize <= 0 {
		c.PerIPSize = defaults.PerIPSize
	}

	if c.PerIPTTL <= 0 {
		c.PerIPTTL = defaults.PerIPTTL
	}

	return c
}
