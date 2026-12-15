package resolvers

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bittorrent"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/health"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/metrics/queuemetrics"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/metrics/torrentmetrics"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/prowlarr"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/manager"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/rss"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	Dao                  *dao.Query
	Search               search.Search
	Workers              worker.Registry
	Checker              health.Checker
	QueueMetricsClient   queuemetrics.Client
	QueueManager         manager.Manager
	TorrentMetricsClient torrentmetrics.Client
	Processor            processor.Processor
	BlockingManager      blocking.Manager
	PeerRefresher        dhtcrawler.PeerRefresher
	SavedSearch          savedsearch.Service
	RssFeed              rss.Service
	Prowlarr             prowlarr.Service
	Bittorrent           bittorrent.Service
	Auth                 auth.Service
}
