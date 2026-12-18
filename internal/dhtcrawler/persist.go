package dhtcrawler

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bloom"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/prometheus/client_golang/prometheus"
	"gorm.io/gorm/clause"
)

type persistBatch struct {
	torrents       []*model.Torrent
	files          []*model.TorrentFile
	sources        []*model.TorrentsTorrentSource
	scrapedSources []*model.TorrentsTorrentSource
	pieces         []*model.TorrentPieces
	queueJobs      []*model.QueueJob
	hashMap        map[protocol.ID]infoHashWithMetaInfo
	hashesToBlock  []protocol.ID
}

// runPersistTorrents waits on the persistTorrents channel, and persists torrents to the database in batches.
// After persisting each batch it will publish a message to the classifier,
// and forward the hash on the scrape channel to attempt finding the seeders/leechers.
func (c *crawler) runPersistTorrents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case is := <-c.persistTorrents.Out():
			batch := c.preparePersistBatch(ctx, is)

			c.blockPrePersistHashes(ctx, batch.hashesToBlock)

			if len(batch.torrents) == 0 {
				continue
			}

			sort.Slice(batch.torrents, func(i, j int) bool {
				return bytes.Compare(
					batch.torrents[i].InfoHash[:],
					batch.torrents[j].InfoHash[:],
				) < 0
			})

			if persistErr := c.dao.Transaction(func(tx *dao.Query) error {
				if err := tx.WithContext(ctx).Torrent.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: string(c.dao.Torrent.InfoHash.ColumnName())}},
					DoUpdates: clause.AssignmentColumns([]string{
						string(c.dao.Torrent.Name.ColumnName()),
						string(c.dao.Torrent.Size.ColumnName()),
						string(c.dao.Torrent.Private.ColumnName()),
						string(c.dao.Torrent.FilesStatus.ColumnName()),
						string(c.dao.Torrent.FilesCount.ColumnName()),
						string(c.dao.Torrent.UpdatedAt.ColumnName()),
					}),
				}).CreateInBatches(batch.torrents, 100); err != nil {
					return err
				}
				if len(batch.files) > 0 {
					if err := tx.WithContext(ctx).TorrentFile.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(batch.files, 100); err != nil {
						return err
					}
				}
				if len(batch.sources) > 0 {
					if err := tx.WithContext(ctx).TorrentsTorrentSource.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(batch.sources, 100); err != nil {
						return err
					}
				}
				if len(batch.scrapedSources) > 0 {
					err := upsertDHTTorrentSources(ctx, tx, batch.scrapedSources)
					if err != nil {
						return err
					}
				}
				if c.savePieces {
					if err := tx.WithContext(ctx).TorrentPieces.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(batch.pieces, 10); err != nil {
						return err
					}
				}
				if len(batch.queueJobs) > 0 {
					return tx.WithContext(ctx).QueueJob.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(batch.queueJobs, 10)
				}
				return nil
			}); persistErr != nil {
				c.logger.Errorf("error persisting torrents: %s", persistErr)
			} else {
				c.persistedTotal.With(prometheus.Labels{metricLabelEntity: "Torrent"}).
					Add(float64(len(batch.torrents)))

				if len(batch.scrapedSources) > 0 {
					c.persistedTotal.With(prometheus.Labels{metricLabelEntity: "TorrentsTorrentSource"}).
						Add(float64(len(batch.scrapedSources)))
				}

				c.logger.Debugw("persisted torrents", "count", len(batch.torrents))

				for _, i := range batch.hashMap {
					if i.scrape != nil || c.scrape == nil {
						continue
					}

					select {
					case c.scrape.In() <- i.nodeHasPeersForHash:
					default:
					}
				}
			}
		}
	}
}

func (c *crawler) preparePersistBatch(ctx context.Context, is []infoHashWithMetaInfo) persistBatch {
	batch := persistBatch{
		torrents: make([]*model.Torrent, 0, len(is)),
		hashMap:  make(map[protocol.ID]infoHashWithMetaInfo, len(is)),
	}
	seen := make(map[protocol.ID]struct{}, len(is))
	hashesToClassify := make([]protocol.ID, 0, classifyBatchSize)

	flushHashesToClassify := func() {
		if len(hashesToClassify) > 0 {
			job, err := processor.NewQueueJob(processor.MessageParams{
				InfoHashes: hashesToClassify,
			},
				// delay the classifier by a minute to allow time for the S/L scrape:
				model.QueueJobDelayBy(time.Minute),
			)
			if err != nil {
				if c.logger != nil {
					c.logger.Errorf("error creating queue job: %s", err.Error())
				}
			} else {
				batch.queueJobs = append(batch.queueJobs, &job)
			}
		}

		hashesToClassify = make([]protocol.ID, 0, classifyBatchSize)
	}

	type persistCandidate struct {
		item    infoHashWithMetaInfo
		torrent model.Torrent
	}

	candidates := make([]persistCandidate, 0, len(is))

	for _, i := range is {
		if _, ok := seen[i.infoHash]; ok {
			continue
		}

		seen[i.infoHash] = struct{}{}

		t, err := createTorrentModel(i.infoHash, i.metaInfo, c.savePieces, c.saveFilesThreshold)
		if err != nil {
			if c.logger != nil {
				c.logger.Errorf("error creating torrent model: %s", err.Error())
			}

			continue
		}

		candidates = append(candidates, persistCandidate{
			item:    i,
			torrent: t,
		})
	}

	blocked := make([]bool, len(candidates))

	if c.preClassifyEnabled && c.classifierRunner != nil && len(candidates) > 0 {
		classifyCandidate := func(cand persistCandidate) bool {
			tForClassify := cand.torrent

			if cand.item.scrape != nil {
				if src, srcErr := createTorrentSourceModel(*cand.item.scrape); srcErr == nil {
					tForClassify.Sources = []model.TorrentsTorrentSource{src}
				}
			}

			return c.shouldBlockPrePersist(ctx, tForClassify)
		}

		if len(candidates) == 1 {
			blocked[0] = classifyCandidate(candidates[0])
		} else {
			var wg sync.WaitGroup

			for idx, cand := range candidates {
				wg.Add(1)

				go func(i int, pc persistCandidate) {
					defer wg.Done()

					blocked[i] = classifyCandidate(pc)
				}(idx, cand)
			}

			wg.Wait()
		}
	}

	for idx, cand := range candidates {
		i := cand.item
		t := cand.torrent

		if blocked[idx] {
			batch.hashesToBlock = append(batch.hashesToBlock, i.infoHash)

			if c.preBlockedTotal != nil {
				c.preBlockedTotal.With(prometheus.Labels{"reason": "classifier_delete"}).Inc()
			}

			continue
		}

		batch.hashMap[i.infoHash] = i

		for _, f := range t.Files {
			fc := f
			batch.files = append(batch.files, &fc)
		}

		t.Files = nil

		if i.scrape != nil {
			if src, srcErr := createTorrentSourceModel(*i.scrape); srcErr != nil {
				if c.logger != nil {
					c.logger.Errorf("error creating torrent source model: %s", srcErr.Error())
				}
			} else {
				batch.scrapedSources = append(batch.scrapedSources, &src)
				t.Sources = nil
			}
		}

		for _, s := range t.Sources {
			sc := s
			batch.sources = append(batch.sources, &sc)
		}

		t.Sources = nil
		if c.savePieces {
			pc := t.Pieces
			batch.pieces = append(batch.pieces, &pc)
			t.Pieces = model.TorrentPieces{}
		}

		batch.torrents = append(batch.torrents, &t)

		hashesToClassify = append(hashesToClassify, i.infoHash)
		if len(hashesToClassify) >= classifyBatchSize {
			flushHashesToClassify()
		}
	}

	flushHashesToClassify()

	return batch
}

func createTorrentModel(
	hash protocol.ID,
	info metainfo.Info,
	savePieces bool,
	saveFilesThreshold uint,
) (model.Torrent, error) {
	if info.Length < 0 {
		return model.Torrent{}, errors.New("negative torrent length")
	}

	for _, file := range info.Files {
		if file.Length < 0 {
			return model.Torrent{}, errors.New("negative file length")
		}
	}

	totalLen := info.TotalLength()
	if totalLen < 0 {
		return model.Torrent{}, errors.New("negative total torrent length")
	}

	name := info.BestName()

	private := false
	if info.Private != nil {
		private = *info.Private
	}

	var filesCount model.NullUint

	filesStatus := model.FilesStatusSingle
	files := make([]model.TorrentFile, 0, min(int(saveFilesThreshold), len(info.Files)))

	if len(info.Files) > 0 {
		filesStatus = model.FilesStatusMulti
		nonPaddingFiles := 0
		seenPaths := make(map[string]struct{}, min(int(saveFilesThreshold), len(info.Files)))

		for i, file := range info.Files {
			if metainfo.IsPaddingFile(file) {
				continue
			}

			if nonPaddingFiles >= int(saveFilesThreshold) {
				filesStatus = model.FilesStatusOverThreshold
			} else {
				// Keep the first occurrence of a duplicate path, matching the old
				// (info_hash, path) primary key behavior for malformed metadata.
				path := file.DisplayPath(&info)
				if _, ok := seenPaths[path]; ok {
					continue
				}

				seenPaths[path] = struct{}{}

				// Persist only the subset of files we keep locally;
				// the DB entry count still reflects every non-padding file.
				files = append(files, model.TorrentFile{
					InfoHash:  hash,
					Index:     uint(i),
					Path:      path,
					Extension: model.FileExtensionFromPath(path),
					Size:      uint(file.Length),
				})
			}

			nonPaddingFiles++
		}

		filesCount = model.NewNullUint(uint(nonPaddingFiles))
	}

	var extension model.NullString
	if filesStatus == model.FilesStatusSingle {
		extension = model.FileExtensionFromPath(name)
	}

	var pieces model.TorrentPieces
	if savePieces {
		pieces = model.TorrentPieces{
			InfoHash:    hash,
			PieceLength: info.PieceLength,
			Pieces:      info.Pieces,
		}
	}

	return model.Torrent{
		InfoHash:    hash,
		Name:        name,
		Size:        uint(info.TotalLength()),
		Private:     private,
		Pieces:      pieces,
		Files:       files,
		FilesStatus: filesStatus,
		Extension:   extension,
		FilesCount:  filesCount,
		Sources: []model.TorrentsTorrentSource{
			{
				Source:   torrentSourceDHT,
				InfoHash: hash,
			},
		},
	}, nil
}

func (c *crawler) shouldBlockPrePersist(ctx context.Context, t model.Torrent) bool {
	if !c.preClassifyEnabled || c.classifierRunner == nil {
		return false
	}

	workflow := c.classifierWorkflow
	if workflow == "" {
		workflow = "default"
	}

	_, err := c.classifierRunner.Run(ctx, workflow, classifier.Flags{
		"apis_enabled":         false,
		"local_search_enabled": false,
		"pre_persist":          true,
	}, t)
	if err == nil {
		return false
	}

	if errors.Is(err, classification.ErrDeleteTorrent) {
		return true
	}

	if c.logger != nil {
		c.logger.Debugw(
			"pre-persistence classification failed; continuing",
			"info_hash", t.InfoHash,
			"error", err,
		)
	}

	return false
}

func (c *crawler) blockPrePersistHashes(ctx context.Context, hashes []protocol.ID) {
	if len(hashes) == 0 || c.blockingManager == nil {
		return
	}

	blockCtx, blockCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer blockCancel()

	if err := c.blockingManager.Block(blockCtx, hashes, false); err != nil && c.logger != nil {
		c.logger.Debugw(
			"failed to block pre-persistence rejected torrents",
			"count", len(hashes),
			"error", err,
		)
	}
}

const (
	classifyBatchSize = 100
	metricLabelEntity = "entity"
)

// runPersistSources waits on the persistSources channel for scraped torrents, and persists sources
// (which includes discovery date, seeders and leechers) to the database in batches.
func (c *crawler) runPersistSources(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case scrapes := <-c.persistSources.Out():
			srcs := make([]*model.TorrentsTorrentSource, 0, len(scrapes))

			hashSet := make(map[protocol.ID]struct{}, len(scrapes))
			for _, s := range scrapes {
				if _, ok := hashSet[s.infoHash]; ok {
					continue
				}

				hashSet[s.infoHash] = struct{}{}

				if src, err := createTorrentSourceModel(s); err != nil {
					c.logger.Errorf("error creating torrent source model: %s", err.Error())
				} else {
					srcs = append(srcs, &src)
				}
			}

			if len(srcs) == 0 {
				continue
			}

			persistedCount, persistErr := c.persistTorrentSourcesBatch(ctx, srcs)
			if persistErr != nil {
				c.logger.Errorf("error persisting torrent sources: %s", persistErr.Error())
			} else {
				c.persistedTotal.With(prometheus.Labels{metricLabelEntity: "TorrentsTorrentSource"}).
					Add(float64(persistedCount))
				c.logger.Debugw("persisted torrent sources", "count", persistedCount)
			}
		}
	}
}

func (c *crawler) persistTorrentSourcesBatch(
	ctx context.Context,
	srcs []*model.TorrentsTorrentSource,
) (int, error) {
	var persistedCount int

	err := c.dao.Transaction(func(tx *dao.Query) error {
		validSrcs, filterErr := filterExistingTorrentSources(ctx, tx, srcs)
		if filterErr != nil {
			return filterErr
		}

		if len(validSrcs) == 0 {
			return nil
		}

		if upsertErr := upsertDHTTorrentSources(ctx, tx, validSrcs); upsertErr != nil {
			return upsertErr
		}

		if syncErr := syncTorrentContentPeerCounts(ctx, tx, validSrcs); syncErr != nil {
			return syncErr
		}

		persistedCount = len(validSrcs)

		return nil
	})

	return persistedCount, err
}

func syncTorrentContentPeerCounts(
	ctx context.Context,
	tx *dao.Query,
	srcs []*model.TorrentsTorrentSource,
) error {
	if len(srcs) == 0 {
		return nil
	}

	valuers := make([]driver.Valuer, 0, len(srcs))
	for _, s := range srcs {
		valuers = append(valuers, s.InfoHash)
	}

	return tx.TorrentContent.WithContext(ctx).UnderlyingDB().Exec(
		`UPDATE torrent_contents tc
SET seeders = agg.max_seeders, leechers = agg.max_leechers
FROM (
	SELECT info_hash, MAX(seeders) AS max_seeders, MAX(leechers) AS max_leechers
	FROM torrents_torrent_sources
	WHERE info_hash IN ?
	GROUP BY info_hash
) agg
WHERE tc.info_hash = agg.info_hash
	AND (tc.seeders IS DISTINCT FROM agg.max_seeders OR tc.leechers IS DISTINCT FROM agg.max_leechers)`,
		valuers,
	).Error
}

func dhtSourceOnConflictClause(q *dao.Query) clause.OnConflict {
	return clause.OnConflict{
		Columns: []clause.Column{
			{Name: string(q.TorrentsTorrentSource.InfoHash.ColumnName())},
			{Name: string(q.TorrentsTorrentSource.Source.ColumnName())},
		},
		DoUpdates: clause.AssignmentColumns([]string{
			string(q.TorrentsTorrentSource.Seeders.ColumnName()),
			string(q.TorrentsTorrentSource.Leechers.ColumnName()),
			// sets to null, fixes torrents indexed before 0.8.0 with published_at
			// 0001-01-01 00:00:00+00:
			string(q.TorrentsTorrentSource.PublishedAt.ColumnName()),
			string(q.TorrentsTorrentSource.UpdatedAt.ColumnName()),
		}),
	}
}

func upsertDHTTorrentSources(
	ctx context.Context,
	q *dao.Query,
	srcs []*model.TorrentsTorrentSource,
) error {
	if len(srcs) == 0 {
		return nil
	}

	return q.TorrentsTorrentSource.WithContext(ctx).
		Clauses(dhtSourceOnConflictClause(q)).
		CreateInBatches(srcs, 100)
}

// existingTorrentLockQuery locks surviving parent torrent rows in share mode so
// concurrent deletes skip locked or already-deleted hashes instead of tripping the
// torrents_torrent_sources_info_hash_fkey constraint.
func existingTorrentLockQuery(
	ctx context.Context,
	tx *dao.Query,
	valuers ...driver.Valuer,
) dao.ITorrentDo {
	return tx.Torrent.WithContext(ctx).
		Select(tx.Torrent.InfoHash).
		Where(tx.Torrent.InfoHash.In(valuers...)).
		Order(tx.Torrent.InfoHash).
		Clauses(clause.Locking{
			Strength: clause.LockingStrengthShare,
			Options:  clause.LockingOptionsSkipLocked,
		})
}

func filterExistingTorrentSources(
	ctx context.Context,
	tx *dao.Query,
	srcs []*model.TorrentsTorrentSource,
) ([]*model.TorrentsTorrentSource, error) {
	if len(srcs) == 0 {
		return nil, nil
	}

	valuers := make([]driver.Valuer, 0, len(srcs))
	for _, s := range srcs {
		valuers = append(valuers, s.InfoHash)
	}

	existingTorrents, err := existingTorrentLockQuery(ctx, tx, valuers...).Find()
	if err != nil {
		return nil, err
	}

	return retainExistingTorrentSources(existingTorrents, srcs), nil
}

func retainExistingTorrentSources(
	existingTorrents []*model.Torrent,
	srcs []*model.TorrentsTorrentSource,
) []*model.TorrentsTorrentSource {
	if len(existingTorrents) == 0 {
		return nil
	}

	existing := make(map[protocol.ID]struct{}, len(existingTorrents))
	for _, t := range existingTorrents {
		existing[t.InfoHash] = struct{}{}
	}

	valid := make([]*model.TorrentsTorrentSource, 0, len(existingTorrents))

	for _, s := range srcs {
		if _, ok := existing[s.InfoHash]; ok {
			valid = append(valid, s)
		}
	}

	sort.Slice(valid, func(i, j int) bool {
		return bytes.Compare(valid[i].InfoHash[:], valid[j].InfoHash[:]) < 0
	})

	return valid
}

func createTorrentSourceModel(
	result infoHashWithScrape,
) (model.TorrentsTorrentSource, error) {
	seeders := model.NewNullUint(bloom.SafeApproximatedSize(&result.bfsd))
	leechers := model.NewNullUint(bloom.SafeApproximatedSize(&result.bfpe))

	return model.TorrentsTorrentSource{
		Source:   torrentSourceDHT,
		InfoHash: result.infoHash,
		Seeders:  seeders,
		Leechers: leechers,
	}, nil
}
