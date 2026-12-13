package prowlarr

import (
	"strings"
	"time"
)

const (
	defaultPollInterval    = 15 * time.Minute
	defaultRateLimit       = time.Second
	defaultTimeout         = 30 * time.Second
	defaultItemLimit       = 100
	maxItemLimit           = 500
	defaultMaxFeedBytes    = 10 << 20
	defaultMaxTorrentBytes = 10 << 20
)

// Config configures the bi-directional Prowlarr crawler via YAML/environment variables.
type Config struct {
	Enabled           bool
	URL               string
	APIKey            string
	PollInterval      time.Duration
	IndexerIDs        []int `config:"indexer_ids,indexer_i_ds"`
	ExcludeIndexerIDs []int `config:"exclude_indexer_ids,exclude_indexer_i_ds"`
	Categories        []int
	Limit             int
	FetchMetadata     bool
	RateLimit         time.Duration
	Timeout           time.Duration
	MaxFeedBytes      int64
	MaxTorrentBytes   int64
	SkipBitmagnetSelf bool
}

func NewDefaultConfig() Config {
	return Config{
		Enabled:           false,
		PollInterval:      defaultPollInterval,
		Limit:             defaultItemLimit,
		FetchMetadata:     true,
		RateLimit:         defaultRateLimit,
		Timeout:           defaultTimeout,
		MaxFeedBytes:      defaultMaxFeedBytes,
		MaxTorrentBytes:   defaultMaxTorrentBytes,
		SkipBitmagnetSelf: true,
	}
}

func (c Config) normalized() Config {
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.APIKey = strings.TrimSpace(c.APIKey)

	if c.PollInterval <= 0 {
		c.PollInterval = defaultPollInterval
	}

	if c.Limit <= 0 {
		c.Limit = defaultItemLimit
	} else if c.Limit > maxItemLimit {
		c.Limit = maxItemLimit
	}

	if c.RateLimit < 0 {
		c.RateLimit = 0
	}

	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}

	if c.MaxFeedBytes <= 0 {
		c.MaxFeedBytes = defaultMaxFeedBytes
	}

	if c.MaxTorrentBytes <= 0 {
		c.MaxTorrentBytes = defaultMaxTorrentBytes
	}

	return c
}

// IsConfigured reports whether both URL and API key are provided.
func (c Config) IsConfigured() bool {
	return strings.TrimSpace(c.URL) != "" && strings.TrimSpace(c.APIKey) != ""
}
