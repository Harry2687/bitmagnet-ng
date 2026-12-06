package dhtcrawler

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/bloom"
	"github.com/bitmagnet-io/bitmagnet/internal/database/dao"
	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/bitmagnet-io/bitmagnet/internal/processor"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/metainfo"
	"github.com/prometheus/client_golang/prometheus"
	"gorm.io/gorm/clause"
)

// runPersistTorrents waits on the persistTorrents channel, and persists torrents to the database in batches.
// After persisting each batch it will publish a message to the classifier,
// and forward the hash on the scrape channel to attempt finding the seeders/leechers.
func (c *crawler) runPersistTorrents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case is := <-c.persistTorrents.Out():
			torrentsToPersist := make([]*model.Torrent, 0, len(is))

			var torrentFilesToPersist []*model.TorrentFile

			var torrentSourcesToPersist []*model.TorrentsTorrentSource

			var scrapedSourcesToPersist []*model.TorrentsTorrentSource

			var torrentPiecesToPersist []*model.TorrentPieces

			var queueJobsToPersist []*model.QueueJob

			hashMap := make(map[protocol.ID]infoHashWithMetaInfo, len(is))

			var hashesToClassify []protocol.ID

			flushHashesToClassify := func() {
				if len(hashesToClassify) > 0 {
					job, err := processor.NewQueueJob(processor.MessageParams{
						InfoHashes: hashesToClassify,
					},
						// delay the classifier by a minute to allow time for the S/L scrape:
						model.QueueJobDelayBy(time.Minute),
					)
					if err != nil {
						c.logger.Errorf("error creating queue job: %s", err.Error())
					} else {
						queueJobsToPersist = append(queueJobsToPersist, &job)
					}
				}

				hashesToClassify = make([]protocol.ID, 0, classifyBatchSize)
			}
			flushHashesToClassify()

			for _, i := range is {
				if _, ok := hashMap[i.infoHash]; ok {
					continue
				}

				hashMap[i.infoHash] = i

				if t, err := createTorrentModel(
					i.infoHash, i.metaInfo, c.savePieces, c.saveFilesThreshold); err != nil {
					c.logger.Errorf("error creating torrent model: %s", err.Error())
				} else {
					for _, f := range t.Files {
						fc := f
						torrentFilesToPersist = append(torrentFilesToPersist, &fc)
					}

					t.Files = nil

					if i.scrape != nil {
						if src, srcErr := createTorrentSourceModel(*i.scrape); srcErr != nil {
							c.logger.Errorf("error creating torrent source model: %s", srcErr.Error())
						} else {
							scrapedSourcesToPersist = append(scrapedSourcesToPersist, &src)
							t.Sources = nil
						}
					}

					for _, s := range t.Sources {
						sc := s
						torrentSourcesToPersist = append(torrentSourcesToPersist, &sc)
					}

					t.Sources = nil
					if c.savePieces {
						pc := t.Pieces
						torrentPiecesToPersist = append(torrentPiecesToPersist, &pc)
						t.Pieces = model.TorrentPieces{}
					}

					torrentsToPersist = append(torrentsToPersist, &t)

					hashesToClassify = append(hashesToClassify, i.infoHash)
					if len(hashesToClassify) >= classifyBatchSize {
						flushHashesToClassify()
					}
				}
			}

			flushHashesToClassify()

			if len(torrentsToPersist) == 0 {
				continue
			}

			sort.Slice(torrentsToPersist, func(i, j int) bool {
				return bytes.Compare(
					torrentsToPersist[i].InfoHash[:],
					torrentsToPersist[j].InfoHash[:],
				) < 0
			})

			if persistErr := c.dao.Transaction(func(tx *dao.Query) error {
				if err := tx.WithContext(ctx).Torrent.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: string(c.dao.Torrent.InfoHash.ColumnName())}},
					DoUpdates: clause.AssignmentColumns([]string{
						string(c.dao.Torrent.Name.ColumnName()),
						string(c.dao.Torrent.FilesStatus.ColumnName()),
						string(c.dao.Torrent.FilesCount.ColumnName()),
						string(c.dao.Torrent.UpdatedAt.ColumnName()),
					}),
				}).CreateInBatches(torrentsToPersist, 100); err != nil {
					return err
				}
				if len(torrentFilesToPersist) > 0 {
					if err := tx.WithContext(ctx).TorrentFile.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(torrentFilesToPersist, 100); err != nil {
						return err
					}
				}
				if len(torrentSourcesToPersist) > 0 {
					if err := tx.WithContext(ctx).TorrentsTorrentSource.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(torrentSourcesToPersist, 100); err != nil {
						return err
					}
				}
				if len(scrapedSourcesToPersist) > 0 {
					err := upsertDHTTorrentSources(ctx, tx, scrapedSourcesToPersist)
					if err != nil {
						return err
					}
				}
				if c.savePieces {
					if err := tx.WithContext(ctx).TorrentPieces.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(torrentPiecesToPersist, 10); err != nil {
						return err
					}
				}
				if len(queueJobsToPersist) > 0 {
					return tx.WithContext(ctx).QueueJob.Clauses(clause.OnConflict{
						DoNothing: true,
					}).CreateInBatches(queueJobsToPersist, 10)
				}
				return nil
			}); persistErr != nil {
				c.logger.Errorf("error persisting torrents: %s", persistErr)
			} else {
				c.persistedTotal.With(prometheus.Labels{"entity": "Torrent"}).Add(float64(len(torrentsToPersist)))

				if len(scrapedSourcesToPersist) > 0 {
					c.persistedTotal.With(prometheus.Labels{"entity": "TorrentsTorrentSource"}).
						Add(float64(len(scrapedSourcesToPersist)))
				}

				c.logger.Debugw("persisted torrents", "count", len(torrentsToPersist))

				for _, i := range hashMap {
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
			if isPaddingFile(file) {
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
					InfoHash: hash,
					Index:    uint(i),
					Path:     path,
					Size:     uint(file.Length),
				})
			}

			nonPaddingFiles++
		}

		filesCount = model.NewNullUint(uint(nonPaddingFiles))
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
		FilesCount:  filesCount,
		Sources: []model.TorrentsTorrentSource{
			{
				Source:   "dht",
				InfoHash: hash,
			},
		},
	}, nil
}

func isPaddingFile(file metainfo.FileInfo) bool {
	if strings.Contains(file.Attr, "p") {
		return true
	}

	pathSegments := file.BestPath()
	if len(pathSegments) > 0 {
		lastSegment := pathSegments[len(pathSegments)-1]
		if strings.HasPrefix(lastSegment, "_____padding_file_") {
			return true
		}
	}

	if len(pathSegments) > 1 {
		for i := range len(pathSegments) - 1 {
			if pathSegments[i] != ".pad" {
				continue
			}

			if size, err := strconv.ParseInt(pathSegments[i+1], 10, 64); err == nil && size == file.Length {
				// Recommended BEP47 path format: .pad/<length>.
				return true
			}
		}
	}

	return false
}

const classifyBatchSize = 100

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
				c.persistedTotal.With(prometheus.Labels{"entity": "TorrentsTorrentSource"}).Add(float64(persistedCount))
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
		Source:   "dht",
		InfoHash: result.infoHash,
		Seeders:  seeders,
		Leechers: leechers,
	}, nil
}
