package rss

import "time"

const (
	defaultTickInterval     = time.Minute
	defaultHTTPTimeout      = 30 * time.Second
	defaultMaxFeedBytes     = 10 << 20
	defaultMaxTorrentBytes  = 10 << 20
	defaultPollIntervalSecs = 900
	minPollIntervalSecs     = 60
	maxPollIntervalSecs     = 7 * 24 * 3600
)

// Config controls the built-in RSS feed poller worker and outbound HTTP limits.
type Config struct {
	Enabled         bool
	TickInterval    time.Duration
	DefaultTimeout  time.Duration
	MaxFeedBytes    int64
	MaxTorrentBytes int64
	AllowPrivate    bool
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:         true,
		TickInterval:    defaultTickInterval,
		DefaultTimeout:  defaultHTTPTimeout,
		MaxFeedBytes:    defaultMaxFeedBytes,
		MaxTorrentBytes: defaultMaxTorrentBytes,
		AllowPrivate:    false,
	}
}

func (c Config) normalized() Config {
	if c.TickInterval <= 0 {
		c.TickInterval = defaultTickInterval
	}

	if c.DefaultTimeout <= 0 {
		c.DefaultTimeout = defaultHTTPTimeout
	}

	if c.MaxFeedBytes <= 0 {
		c.MaxFeedBytes = defaultMaxFeedBytes
	}

	if c.MaxTorrentBytes <= 0 {
		c.MaxTorrentBytes = defaultMaxTorrentBytes
	}

	return c
}
