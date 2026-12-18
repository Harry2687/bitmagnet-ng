package dhtcrawler

import (
	"time"
)

type Config struct {
	// ScalingFactor is a rough proxy for resource usage of the crawler; concurrency and buffer size of the various
	// pipeline channels are multiplied by this value. Diminishing returns may result from exceeding the
	// default value of 10. Since the software has not been tested on a wide variety of hardware and network
	// conditions; your mileage may vary here...
	ScalingFactor                uint
	BootstrapNodes               []string
	ReseedBootstrapNodesInterval time.Duration
	// SaveFilesThreshold specifies a maximum number of files in a torrent before file information is discarded.
	// Some torrents contain thousands of files which can severely impact performance and uses a lot of disk space.
	SaveFilesThreshold uint
	// SavePieces when true, torrent pieces will be persisted to the database.
	// The pieces take up quite a lot of space, and aren't currently very useful,
	// but they may be used by future features.
	SavePieces bool
	// RescrapeThreshold is the amount of time that must pass before a torrent is rescraped
	// to count seeders and leechers.
	RescrapeThreshold time.Duration
	// DBSizeLimit specifies a maximum PostgreSQL database size in bytes before the DHT crawler pauses.
	// A value of 0 disables the limit.
	DBSizeLimit uint64
	// DBSizeCheckInterval specifies how often the PostgreSQL database size is checked when DBSizeLimit > 0.
	DBSizeCheckInterval time.Duration
	// DBPruneOnLimit when true deletes batches of the oldest unclassified torrents
	// whenever DBSizeLimit is exceeded.
	DBPruneOnLimit bool
	// DBPruneBatchSize specifies the maximum number of oldest unclassified torrents deleted per check interval
	// when DBPruneOnLimit is enabled.
	DBPruneBatchSize uint
	// PreClassifyEnabled runs the deterministic classifier rules before persisting DHT torrents
	// so banned or deleted releases can be blocked without hitting the database.
	PreClassifyEnabled bool
	// PeerRefreshEnabled periodically refreshes stale DHT torrent seeder/leecher counts in the background.
	PeerRefreshEnabled bool
	// PeerRefreshInterval specifies how often the background peer refresh loop wakes up.
	PeerRefreshInterval time.Duration
	// PeerRefreshBatchSize limits how many stale info hashes are refreshed per tick (capped at 25).
	PeerRefreshBatchSize uint
	// PeerRefreshStaleAfter specifies the age after which a DHT source's peer counts are eligible for refresh.
	PeerRefreshStaleAfter time.Duration
	// PeerRefreshReprocessOnChange enqueues lightweight classifier reprocessing when peer liveness changes.
	PeerRefreshReprocessOnChange bool
}

func NewDefaultConfig() Config {
	return Config{
		ScalingFactor:                10,
		BootstrapNodes:               defaultBootstrapNodes,
		ReseedBootstrapNodesInterval: time.Minute * 10,
		SaveFilesThreshold:           100,
		SavePieces:                   false,
		RescrapeThreshold:            time.Hour * 24 * 30,
		DBSizeLimit:                  0,
		DBSizeCheckInterval:          time.Minute,
		DBPruneOnLimit:               false,
		DBPruneBatchSize:             1000,
		PreClassifyEnabled:           true,
		PeerRefreshEnabled:           false,
		PeerRefreshInterval:          time.Minute * 5,
		PeerRefreshBatchSize:         peerRefreshMaxBatchSize,
		PeerRefreshStaleAfter:        time.Hour * 24 * 7,
		PeerRefreshReprocessOnChange: false,
	}
}

// https://github.com/anacrolix/dht/blob/master/dht.go
var defaultBootstrapNodes = []string{
	"router.utorrent.com:6881",
	"router.bittorrent.com:6881",
	"dht.transmissionbt.com:6881",
	"dht.aelitis.com:6881",     // Vuze
	"router.silotis.us:6881",   // IPv6
	"dht.libtorrent.org:25401", // @arvidn's
	"dht.anacrolix.link:42069",
	"router.bittorrent.cloud:42069",
	"router.bitcomet.com:6881",
}
