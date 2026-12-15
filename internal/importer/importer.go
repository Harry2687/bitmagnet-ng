package importer

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"gorm.io/gorm/clause"
)

type Importer interface {
	New(ctx context.Context, info Info) ActiveImport
}

type Info struct {
	ID string
}

type ImportStats struct {
	ImportedItems   int
	FailedItems     int
	MetadataPending int
}

type importer struct {
	dao         *dao.Query
	bufferSize  uint
	maxWaitTime time.Duration
}

var ErrImportClosed = errors.New("import closed")

func (i importer) New(ctx context.Context, info Info) ActiveImport {
	ai := &activeImport{
		importer:        i,
		wg:              &sync.WaitGroup{},
		mutex:           &sync.RWMutex{},
		info:            info,
		itemChan:        make(chan Item),
		importedSources: make(map[string]struct{}),
	}
	ai.run(ctx)

	return ai
}

type ActiveImport interface {
	Import(items ...Item) error
	Drain()
	Closed() bool
	Close() error
	Err() error
	Stats() ImportStats
}

type ImportItemsError struct {
	Items []Item
	Err   error
}

type ImportErrors []ImportItemsError

func (ImportErrors) Error() string {
	return "one or more items failed to import"
}

func (e ImportErrors) IsNil() bool {
	return len(e) == 0
}

func (e ImportErrors) OrNil() error {
	if e.IsNil() {
		return nil
	}

	return e
}

func (e ImportItemsError) Error() string {
	return e.Err.Error()
}

type activeImport struct {
	importer
	wg              *sync.WaitGroup
	stopped         bool
	mutex           *sync.RWMutex
	ctx             context.Context
	stop            context.CancelFunc
	info            Info
	itemChan        chan Item
	itemBuffer      []Item
	importedSources map[string]struct{}
	errors          ImportErrors
	stats           ImportStats
}

func (i *activeImport) run(ctx context.Context) {
	i.mutex.Lock()
	go func() {
		iCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		i.ctx = iCtx
		i.stop = cancel
		i.mutex.Unlock()

		for {
			select {
			case <-iCtx.Done():
				_ = i.Close()
				return
			case item, ok := <-i.itemChan:
				if !ok {
					return
				}

				go i.buffer(item)
			case <-time.After(i.maxWaitTime):
				go i.flush()
			}
		}
	}()
}

func (i *activeImport) buffer(item Item) {
	defer i.wg.Done()
	i.mutex.Lock()
	defer i.mutex.Unlock()

	i.itemBuffer = append(i.itemBuffer, item)
	if len(i.itemBuffer) >= int(i.bufferSize) {
		i.flushLocked()
	}
}

func (i *activeImport) flush() {
	i.mutex.Lock()
	defer i.mutex.Unlock()
	i.flushLocked()
}

func (i *activeImport) flushLocked() {
	if len(i.itemBuffer) == 0 {
		return
	}

	batch := i.itemBuffer
	i.itemBuffer = make([]Item, 0, i.bufferSize)

	validItems := make([]Item, 0, len(batch))

	for _, rawItem := range batch {
		item := rawItem
		if err := item.NormalizeAndValidate(); err != nil {
			i.stats.FailedItems++
			i.errors = append(i.errors, ImportItemsError{
				Items: []Item{rawItem},
				Err:   err,
			})

			continue
		}

		validItems = append(validItems, item)
	}

	if len(validItems) == 0 {
		return
	}

	metadataPending, err := i.persistItems(validItems...)
	if err != nil {
		i.stats.FailedItems += len(validItems)
		i.errors = append(i.errors, ImportItemsError{
			Items: validItems,
			Err:   err,
		})

		return
	}

	i.stats.ImportedItems += len(validItems)
	i.stats.MetadataPending += metadataPending
}

func (i *activeImport) persistItems(items ...Item) (int, error) {
	var sources []*model.TorrentSource

	sourcesMap := make(map[string]struct{})
	torrents := make([]*model.Torrent, 0, len(items))
	torrentFiles := make([]*model.TorrentFile, 0)
	torrentTags := make([]*model.TorrentTag, 0)
	torrentsTorrentSources := make([]*model.TorrentsTorrentSource, 0, len(items))
	torrentHints := make([]*model.TorrentHint, 0, len(items))
	classifyHashes := make([]protocol.ID, 0, len(items))
	fetchJobs := make([]*model.QueueJob, 0)

	for _, item := range items {
		if _, ok1 := i.importedSources[item.Source]; !ok1 {
			if _, ok2 := sourcesMap[item.Source]; !ok2 {
				sources = append(sources, &model.TorrentSource{
					Key:  item.Source,
					Name: item.Source,
				})
				sourcesMap[item.Source] = struct{}{}
			}
		}

		torrent := createTorrentModel(i.info, item)
		if !torrent.Hint.IsNil() {
			hint := torrent.Hint
			torrentHints = append(torrentHints, &hint)
			torrent.Hint = model.TorrentHint{}
		}

		for idx := range torrent.Files {
			f := torrent.Files[idx]
			torrentFiles = append(torrentFiles, &f)
		}

		torrent.Files = nil

		for idx := range torrent.Tags {
			tg := torrent.Tags[idx]
			torrentTags = append(torrentTags, &tg)
		}

		torrent.Tags = nil

		for idx := range torrent.Sources {
			src := torrent.Sources[idx]
			torrentsTorrentSources = append(torrentsTorrentSources, &src)
		}

		torrent.Sources = nil
		torrents = append(torrents, &torrent)

		if item.FetchMetadata && len(item.Files) == 0 {
			fetchJob, fetchJobErr := dhtcrawler.NewFetchMetadataQueueJob(dhtcrawler.FetchMetadataParams{
				InfoHash: item.InfoHash,
				BatchID:  i.info.ID,
			})
			if fetchJobErr != nil {
				return 0, fetchJobErr
			}

			fetchJobs = append(fetchJobs, &fetchJob)
		} else {
			classifyHashes = append(classifyHashes, item.InfoHash)
		}
	}

	var classifyJob *model.QueueJob

	if len(classifyHashes) > 0 {
		job, jobErr := processor.NewQueueJob(processor.MessageParams{
			InfoHashes: classifyHashes,
		}, model.QueueJobPriority(20))
		if jobErr != nil {
			return 0, jobErr
		}

		classifyJob = &job
	}

	err := i.dao.Transaction(func(tx *dao.Query) error {
		if len(sources) > 0 {
			if createSourcesErr := tx.TorrentSource.WithContext(i.ctx).Clauses(clause.OnConflict{
				DoNothing: true,
			}).CreateInBatches(sources, 100); createSourcesErr != nil {
				return createSourcesErr
			}

			for _, s := range sources {
				i.importedSources[s.Key] = struct{}{}
			}
		}

		if createTorrentsErr := tx.Torrent.WithContext(i.ctx).Clauses(clause.OnConflict{
			DoNothing: true,
		}).CreateInBatches(torrents, 100); createTorrentsErr != nil {
			return createTorrentsErr
		}

		if len(torrentFiles) > 0 {
			if createFilesErr := tx.TorrentFile.WithContext(i.ctx).Clauses(clause.OnConflict{
				DoNothing: true,
			}).CreateInBatches(torrentFiles, 100); createFilesErr != nil {
				return createFilesErr
			}
		}

		if len(torrentTags) > 0 {
			if createTagsErr := tx.TorrentTag.WithContext(i.ctx).Clauses(clause.OnConflict{
				DoNothing: true,
			}).CreateInBatches(torrentTags, 100); createTagsErr != nil {
				return createTagsErr
			}
		}

		if len(torrentHints) > 0 {
			if createTorrentHintsErr := tx.TorrentHint.WithContext(i.ctx).Clauses(clause.OnConflict{
				UpdateAll: true,
			}).CreateInBatches(torrentHints, 100); createTorrentHintsErr != nil {
				return createTorrentHintsErr
			}
		}

		if createTorrentsTorrentSourcesErr := tx.TorrentsTorrentSource.WithContext(i.ctx).
			Clauses(clause.OnConflict{
				UpdateAll: true,
			}).
			CreateInBatches(torrentsTorrentSources, 100); createTorrentsTorrentSourcesErr != nil {
			return createTorrentsTorrentSourcesErr
		}

		if classifyJob != nil {
			if err := tx.QueueJob.WithContext(i.ctx).Clauses(clause.OnConflict{
				DoNothing: true,
			}).Create(classifyJob); err != nil {
				return err
			}
		}

		if len(fetchJobs) > 0 {
			if err := tx.QueueJob.WithContext(i.ctx).Clauses(clause.OnConflict{
				DoNothing: true,
			}).CreateInBatches(fetchJobs, 100); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return len(fetchJobs), nil
}

func createTorrentModel(info Info, item Item) model.Torrent {
	filesStatus := model.FilesStatusNoInfo

	var filesCount model.NullUint

	var files []model.TorrentFile

	if len(item.Files) > 0 {
		filesCount = model.NewNullUint(uint(len(item.Files)))

		if len(item.Files) == 1 {
			filesStatus = model.FilesStatusSingle
		} else {
			filesStatus = model.FilesStatusMulti
		}

		files = make([]model.TorrentFile, 0, len(item.Files))
		for idx, f := range item.Files {
			files = append(files, model.TorrentFile{
				InfoHash: item.InfoHash,
				Index:    uint(idx),
				Path:     f.Path,
				Size:     f.Size,
			})
		}
	}

	tags := make([]model.TorrentTag, 0, len(item.Tags))
	for _, tag := range item.Tags {
		tags = append(tags, model.TorrentTag{
			InfoHash: item.InfoHash,
			Name:     tag,
		})
	}

	t := model.Torrent{
		InfoHash:    item.InfoHash,
		Name:        item.Name,
		Size:        item.Size,
		Private:     item.Private,
		FilesStatus: filesStatus,
		FilesCount:  filesCount,
		Files:       files,
		Tags:        tags,
		Sources: []model.TorrentsTorrentSource{
			{
				InfoHash: item.InfoHash,
				Source:   item.Source,
				ImportID: model.NewNullString(info.ID),
				Seeders:  item.Seeders,
				Leechers: item.Leechers,
				PublishedAt: sql.NullTime{
					Time:  item.PublishedAt,
					Valid: !item.PublishedAt.IsZero(),
				},
			},
		},
	}

	releaseYear := item.ReleaseYear
	if releaseYear.IsNil() && !item.ReleaseDate.Year.IsNil() {
		releaseYear = item.ReleaseDate.Year
	}

	if item.ContentType.Valid {
		t.Hint = model.TorrentHint{
			InfoHash:        item.InfoHash,
			ContentType:     item.ContentType.ContentType,
			ContentSource:   item.ContentSource,
			ContentID:       item.ContentID,
			Title:           item.Title,
			ReleaseYear:     releaseYear,
			Languages:       item.Languages,
			Episodes:        item.Episodes,
			VideoResolution: item.VideoResolution,
			VideoSource:     item.VideoSource,
			VideoCodec:      item.VideoCodec,
			Video3D:         item.Video3D,
			VideoModifier:   item.VideoModifier,
			ReleaseGroup:    item.ReleaseGroup,
		}
	}

	return t
}

func (i *activeImport) Import(items ...Item) error {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	if i.stopped {
		return ErrImportClosed
	}

	i.wg.Add(len(items))

	for _, item := range items {
		i.itemChan <- item
	}

	return nil
}

func (i *activeImport) Drain() {
	i.wg.Wait()
}

func (i *activeImport) Err() error {
	i.mutex.RLock()
	defer i.mutex.RUnlock()

	return i.errors.OrNil()
}

func (i *activeImport) Stats() ImportStats {
	i.mutex.RLock()
	defer i.mutex.RUnlock()

	return i.stats
}

func (i *activeImport) ImportErrors() ImportErrors {
	i.mutex.RLock()
	defer i.mutex.RUnlock()

	return i.errors
}

func (i *activeImport) Closed() bool {
	i.mutex.RLock()
	defer i.mutex.RUnlock()

	return i.stopped
}

func (i *activeImport) Close() error {
	i.mutex.Lock()
	defer i.mutex.Unlock()
	i.flushLocked()

	if !i.stopped {
		i.stopped = true
		i.stop()
		close(i.itemChan)
	}

	return i.errors.OrNil()
}
