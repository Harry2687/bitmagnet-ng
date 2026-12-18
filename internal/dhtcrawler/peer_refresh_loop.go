package dhtcrawler

import (
	"context"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"gorm.io/gorm/clause"
)

const (
	defaultPeerRefreshInterval   = 5 * time.Minute
	defaultPeerRefreshStaleAfter = 7 * 24 * time.Hour
	maxPeerRefreshCooldown       = 6 * time.Hour
	maxPeerRefreshFetchLimit     = 100
	maxPeerRefreshAttemptedSize  = 10_000

	peerRefreshStatusUpdated         = "updated"
	peerRefreshStatusFailed          = "failed"
	peerRefreshStatusReprocessQueued = "reprocess_queued"
)

type stalePeerCandidate struct {
	InfoHash protocol.ID    `gorm:"column:info_hash"`
	Seeders  model.NullUint `gorm:"column:seeders"`
}

type peerRefreshLoop struct {
	enabled           bool
	interval          time.Duration
	batchSize         int
	staleAfter        time.Duration
	cooldown          time.Duration
	reprocessOnChange bool
	isPaused          func() bool
	fetchStale        func(ctx context.Context, cutoff time.Time, limit int) ([]stalePeerCandidate, error)
	refreshBatch      func(ctx context.Context, hashes []protocol.ID) ([]PeerRefreshResult, error)
	enqueueReprocess  func(ctx context.Context, hashes []protocol.ID) error
	statusCounter     *prometheus.CounterVec
	logger            *zap.SugaredLogger
	now               func() time.Time

	mu        sync.Mutex
	attempted map[protocol.ID]time.Time
}

func newPeerRefreshLoop(
	cfg Config,
	q *dao.Query,
	refresher PeerRefresher,
	isPaused func() bool,
	statusCounter *prometheus.CounterVec,
	logger *zap.SugaredLogger,
) *peerRefreshLoop {
	if !cfg.PeerRefreshEnabled || refresher == nil {
		return nil
	}

	interval := cfg.PeerRefreshInterval
	if interval <= 0 {
		interval = defaultPeerRefreshInterval
	}

	batchSize := int(cfg.PeerRefreshBatchSize)
	if batchSize <= 0 || batchSize > peerRefreshMaxBatchSize {
		batchSize = peerRefreshMaxBatchSize
	}

	staleAfter := cfg.PeerRefreshStaleAfter
	if staleAfter <= 0 {
		staleAfter = defaultPeerRefreshStaleAfter
	}

	cooldown := min(staleAfter, maxPeerRefreshCooldown)

	return &peerRefreshLoop{
		enabled:           true,
		interval:          interval,
		batchSize:         batchSize,
		staleAfter:        staleAfter,
		cooldown:          cooldown,
		reprocessOnChange: cfg.PeerRefreshReprocessOnChange,
		isPaused:          isPaused,
		fetchStale: func(ctx context.Context, cutoff time.Time, limit int) ([]stalePeerCandidate, error) {
			return queryStaleDHTSources(ctx, q, cutoff, limit)
		},
		refreshBatch: refresher.RefreshPeersBatch,
		enqueueReprocess: func(ctx context.Context, hashes []protocol.ID) error {
			return enqueueChangedReprocess(ctx, q, hashes)
		},
		statusCounter: statusCounter,
		logger:        logger,
		now:           time.Now,
		attempted:     make(map[protocol.ID]time.Time),
	}
}

func (l *peerRefreshLoop) run(ctx context.Context) {
	if l == nil || !l.enabled {
		return
	}

	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.tick(ctx)
		}
	}
}

func (l *peerRefreshLoop) tick(ctx context.Context) {
	if l == nil || !l.enabled || l.fetchStale == nil || l.refreshBatch == nil {
		return
	}

	if l.isPaused != nil && l.isPaused() {
		return
	}

	now := l.now().UTC()
	l.pruneAttempted(now)

	fetchLimit := min(l.batchSize*3, maxPeerRefreshFetchLimit)
	cutoff := now.Add(-l.staleAfter)

	candidates, err := l.fetchStale(ctx, cutoff, fetchLimit)
	if err != nil {
		if l.logger != nil {
			l.logger.Errorw("failed to query stale torrents for peer refresh", "error", err)
		}

		return
	}

	hashes := make([]protocol.ID, 0, min(len(candidates), l.batchSize))
	oldSeedersByHash := make(map[protocol.ID]model.NullUint, min(len(candidates), l.batchSize))

	l.mu.Lock()

	for _, cand := range candidates {
		if lastTried, onCooldown := l.attempted[cand.InfoHash]; onCooldown && now.Sub(lastTried) < l.cooldown {
			continue
		}

		hashes = append(hashes, cand.InfoHash)
		oldSeedersByHash[cand.InfoHash] = cand.Seeders

		if len(hashes) >= l.batchSize {
			break
		}
	}

	l.mu.Unlock()

	if len(hashes) == 0 {
		return
	}

	results, refreshErr := l.refreshBatch(ctx, hashes)
	if refreshErr != nil {
		l.markAttempted(hashes, now)
		l.incCounter(peerRefreshStatusFailed, len(hashes))

		if l.logger != nil {
			l.logger.Errorw("peer refresh batch failed", "count", len(hashes), "error", refreshErr)
		}

		return
	}

	var changedHashes []protocol.ID

	updatedCount := 0
	failedCount := 0

	for _, res := range results {
		if res.Err != nil {
			l.recordAttempt(res.InfoHash, now)

			failedCount++

			continue
		}

		l.clearAttempt(res.InfoHash)

		updatedCount++

		if l.reprocessOnChange && peerLivenessChanged(oldSeedersByHash[res.InfoHash], res.Seeders) {
			changedHashes = append(changedHashes, res.InfoHash)
		}
	}

	l.incCounter(peerRefreshStatusUpdated, updatedCount)
	l.incCounter(peerRefreshStatusFailed, failedCount)

	if len(changedHashes) > 0 && l.enqueueReprocess != nil {
		if enqErr := l.enqueueReprocess(ctx, changedHashes); enqErr != nil {
			if l.logger != nil {
				l.logger.Errorw(
					"failed to enqueue reprocess for peer liveness changes",
					"count", len(changedHashes),
					"error", enqErr,
				)
			}
		} else {
			l.incCounter(peerRefreshStatusReprocessQueued, len(changedHashes))
		}
	}
}

func (l *peerRefreshLoop) pruneAttempted(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for ih, triedAt := range l.attempted {
		if now.Sub(triedAt) >= l.cooldown {
			delete(l.attempted, ih)
		}
	}
}

func (l *peerRefreshLoop) markAttempted(hashes []protocol.ID, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.attempted)+len(hashes) > maxPeerRefreshAttemptedSize {
		clear(l.attempted)
	}

	for _, ih := range hashes {
		l.attempted[ih] = now
	}
}

func (l *peerRefreshLoop) recordAttempt(ih protocol.ID, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.attempted) >= maxPeerRefreshAttemptedSize {
		clear(l.attempted)
	}

	l.attempted[ih] = now
}

func (l *peerRefreshLoop) clearAttempt(ih protocol.ID) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.attempted, ih)
}

func (l *peerRefreshLoop) incCounter(status string, n int) {
	if l.statusCounter != nil && n > 0 {
		l.statusCounter.With(prometheus.Labels{"status": status}).Add(float64(n))
	}
}

func peerLivenessChanged(oldSeeders, newSeeders model.NullUint) bool {
	oldAlive := oldSeeders.Valid && oldSeeders.Uint > 0
	newAlive := newSeeders.Valid && newSeeders.Uint > 0

	return oldAlive != newAlive || (!oldSeeders.Valid && newSeeders.Valid)
}

const staleDHTSourcesSQL = `
SELECT tts.info_hash, tts.seeders
FROM torrents_torrent_sources tts
WHERE tts.source = ?
	AND tts.updated_at < ?
	AND EXISTS (
		SELECT 1
		FROM torrent_contents tc
		WHERE tc.info_hash = tts.info_hash
	)
ORDER BY tts.updated_at ASC
LIMIT ?
`

func queryStaleDHTSources(
	ctx context.Context,
	q *dao.Query,
	cutoff time.Time,
	limit int,
) ([]stalePeerCandidate, error) {
	if limit <= 0 {
		return nil, nil
	}

	var rows []stalePeerCandidate

	err := q.TorrentsTorrentSource.WithContext(ctx).
		UnderlyingDB().
		Raw(staleDHTSourcesSQL, torrentSourceDHT, cutoff, limit).
		Scan(&rows).Error

	return rows, err
}

func enqueueChangedReprocess(ctx context.Context, q *dao.Query, hashes []protocol.ID) error {
	if len(hashes) == 0 {
		return nil
	}

	job, err := processor.NewQueueJob(
		processor.MessageParams{
			InfoHashes:      hashes,
			ClassifierFlags: classifier.Flags{"apis_enabled": false},
		},
		model.QueueJobPriority(10),
	)
	if err != nil {
		return err
	}

	return q.QueueJob.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&job)
}
