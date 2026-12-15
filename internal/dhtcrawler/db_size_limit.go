package dhtcrawler

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"go.uber.org/zap"
)

const (
	defaultDBSizeCheckInterval = time.Minute
	defaultDBPruneBatchSize    = 1000
	emptyPruneBackoffDuration  = 30 * time.Minute
)

type gaugeSetter interface {
	Set(float64)
}

type dbSizeMonitor struct {
	limit                uint64
	checkInterval        time.Duration
	pruneOnLimit         bool
	pruneBatchSize       uint
	paused               atomic.Bool
	pausedState          *concurrency.AtomicValue[bool]
	lastEmptyPruneAt     time.Time
	querySize            func(context.Context) (uint64, error)
	pruneOldUnclassified func(context.Context, uint) (int64, error)
	pausedGauge          gaugeSetter
	logger               *zap.SugaredLogger
}

func newDBSizeMonitor(
	cfg Config,
	q *dao.Query,
	pausedGauge gaugeSetter,
	pausedState *concurrency.AtomicValue[bool],
	logger *zap.SugaredLogger,
) *dbSizeMonitor {
	if cfg.DBSizeLimit == 0 {
		return nil
	}

	checkInterval := cfg.DBSizeCheckInterval
	if checkInterval <= 0 {
		checkInterval = defaultDBSizeCheckInterval
	}

	pruneBatchSize := cfg.DBPruneBatchSize
	if pruneBatchSize == 0 {
		pruneBatchSize = defaultDBPruneBatchSize
	}

	return &dbSizeMonitor{
		limit:          cfg.DBSizeLimit,
		checkInterval:  checkInterval,
		pruneOnLimit:   cfg.DBPruneOnLimit,
		pruneBatchSize: pruneBatchSize,
		pausedState:    pausedState,
		querySize: func(ctx context.Context) (uint64, error) {
			return queryDatabaseSize(ctx, q)
		},
		pruneOldUnclassified: func(ctx context.Context, batchSize uint) (int64, error) {
			return pruneOldestUnclassifiedTorrents(ctx, q, batchSize)
		},
		pausedGauge: pausedGauge,
		logger:      logger,
	}
}

func (m *dbSizeMonitor) isPaused() bool {
	if m == nil {
		return false
	}

	return m.paused.Load()
}

func (m *dbSizeMonitor) check(ctx context.Context) {
	if m == nil || m.limit == 0 || m.querySize == nil {
		return
	}

	size, err := m.querySize(ctx)
	if err != nil {
		if m.logger != nil {
			m.logger.Errorw("failed to check database size", "error", err)
		}

		return
	}

	exceeded := size >= m.limit
	wasPaused := m.paused.Swap(exceeded)

	if m.pausedState != nil {
		m.pausedState.Set(exceeded)
	}

	if m.pausedGauge != nil {
		if exceeded {
			m.pausedGauge.Set(1)
		} else {
			m.pausedGauge.Set(0)
		}
	}

	if exceeded {
		if !wasPaused && m.logger != nil {
			m.logger.Warnw(
				"DHT crawler paused: database size reached configured limit",
				"db_size_bytes", size,
				"db_size_limit_bytes", m.limit,
			)
		}

		if m.pruneOnLimit && m.pruneOldUnclassified != nil {
			if !m.lastEmptyPruneAt.IsZero() && time.Since(m.lastEmptyPruneAt) < emptyPruneBackoffDuration {
				return
			}

			deleted, pruneErr := m.pruneOldUnclassified(ctx, m.pruneBatchSize)

			switch {
			case pruneErr != nil:
				if m.logger != nil {
					m.logger.Errorw("failed to prune old unclassified torrents", "error", pruneErr)
				}
			case deleted > 0:
				m.lastEmptyPruneAt = time.Time{}

				if m.logger != nil {
					m.logger.Infow(
						"pruned old unclassified torrents above database size limit",
						"deleted", deleted,
						"db_size_bytes", size,
						"db_size_limit_bytes", m.limit,
					)
				}
			default:
				m.lastEmptyPruneAt = time.Now()

				if m.logger != nil {
					m.logger.Warnw(
						"no prunable unclassified torrents remain while database "+
							"exceeds size limit; VACUUM FULL or pg_repack may be "+
							"needed to reclaim disk space",
						"db_size_bytes", size,
						"db_size_limit_bytes", m.limit,
					)
				}
			}
		}

		return
	}

	m.lastEmptyPruneAt = time.Time{}

	if wasPaused && m.logger != nil {
		m.logger.Infow(
			"DHT crawler resumed: database size is below configured limit",
			"db_size_bytes", size,
			"db_size_limit_bytes", m.limit,
		)
	}
}

func (m *dbSizeMonitor) run(ctx context.Context) {
	if m == nil || m.limit == 0 {
		return
	}

	ticker := time.NewTicker(m.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.check(ctx)
		}
	}
}

func queryDatabaseSize(ctx context.Context, q *dao.Query) (uint64, error) {
	var size int64

	if err := q.Torrent.WithContext(ctx).UnderlyingDB().
		Raw("SELECT pg_database_size(current_database())").
		Scan(&size).Error; err != nil {
		return 0, err
	}

	if size < 0 {
		return 0, nil
	}

	return uint64(size), nil
}

const pruneOldestUnclassifiedSQL = `
DELETE FROM torrents
WHERE info_hash IN (
	SELECT t.info_hash
	FROM torrents t
	WHERE t.created_at < NOW() - INTERVAL '1 hour'
		AND NOT EXISTS (
			SELECT 1
			FROM torrent_contents tc
			WHERE tc.info_hash = t.info_hash
				AND tc.content_type IS NOT NULL
		)
	ORDER BY t.created_at ASC
	LIMIT ?
)
`

func pruneOldestUnclassifiedTorrents(ctx context.Context, q *dao.Query, batchSize uint) (int64, error) {
	if batchSize == 0 {
		return 0, nil
	}

	res := q.Torrent.WithContext(ctx).UnderlyingDB().Exec(pruneOldestUnclassifiedSQL, batchSize)

	return res.RowsAffected, res.Error
}
