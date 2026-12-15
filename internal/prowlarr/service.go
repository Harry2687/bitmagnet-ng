package prowlarr

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/rss"
	"go.uber.org/zap"
)

const (
	maxSlugLength                  = 48
	protocolTorrent                = "torrent"
	maxConsecutiveDownloadFailures = 5
)

var (
	nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)
	// ErrSyncAlreadyRunning indicates that another Prowlarr sync pass is currently executing.
	ErrSyncAlreadyRunning = errors.New("prowlarr sync already in progress")
)

// Status reports Prowlarr crawler configuration status and per-indexer sync history.
type Status struct {
	Enabled             bool
	Configured          bool
	URL                 string
	PollIntervalSeconds int
	Syncing             bool
	Indexers            []IndexerState
}

// TriggerResult reports the immediate outcome of starting an asynchronous sync.
type TriggerResult struct {
	Started        bool
	AlreadyRunning bool
}

// SyncResult summarizes one Prowlarr sync pass across one or all eligible indexers.
type SyncResult struct {
	IndexersSynced int
	IndexersFailed int
	ItemsFound     int
	Imported       int
	Failed         int
	Errors         []string
}

// Service coordinates Prowlarr indexer discovery and incremental torrent ingestion.
type Service interface {
	Status(ctx context.Context) (Status, error)
	SyncAll(ctx context.Context) (SyncResult, error)
	SyncIndexer(ctx context.Context, indexerID int) (SyncResult, error)
	TriggerSync(indexerID *int) (TriggerResult, error)
	Close()
}

type service struct {
	cfg        Config
	store      Store
	importer   importer.Importer
	httpClient *http.Client
	logger     *zap.SugaredLogger
	now        func() time.Time

	syncMu    sync.Mutex
	syncing   bool
	runCtx    context.Context
	runCancel context.CancelFunc
	wg        sync.WaitGroup
}

func NewService(
	cfg Config,
	store Store,
	imp importer.Importer,
	httpClient *http.Client,
	logger *zap.SugaredLogger,
) Service {
	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	runCtx, runCancel := context.WithCancel(context.Background())

	return &service{
		cfg:        cfg.normalized(),
		store:      store,
		importer:   imp,
		httpClient: httpClient,
		logger:     logger,
		now:        func() time.Time { return time.Now().UTC() },
		runCtx:     runCtx,
		runCancel:  runCancel,
	}
}

func (s *service) tryBeginSync() bool {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if s.syncing {
		return false
	}

	s.syncing = true

	return true
}

func (s *service) endSync() {
	s.syncMu.Lock()
	s.syncing = false
	s.syncMu.Unlock()
}

func (s *service) isSyncing() bool {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	return s.syncing
}

func (s *service) Close() {
	s.runCancel()
	s.wg.Wait()
}

func (s *service) Status(ctx context.Context) (Status, error) {
	states, err := s.store.List(ctx)
	if err != nil {
		return Status{}, err
	}

	return Status{
		Enabled:             s.cfg.Enabled,
		Configured:          s.cfg.IsConfigured(),
		URL:                 s.cfg.URL,
		PollIntervalSeconds: int(s.cfg.PollInterval.Seconds()),
		Syncing:             s.isSyncing(),
		Indexers:            states,
	}, nil
}

func (s *service) SyncAll(ctx context.Context) (SyncResult, error) {
	if !s.tryBeginSync() {
		return SyncResult{}, ErrSyncAlreadyRunning
	}
	defer s.endSync()

	return s.syncLocked(ctx, nil)
}

func (s *service) SyncIndexer(ctx context.Context, indexerID int) (SyncResult, error) {
	if !s.tryBeginSync() {
		return SyncResult{}, ErrSyncAlreadyRunning
	}
	defer s.endSync()

	return s.syncLocked(ctx, &indexerID)
}

func (s *service) TriggerSync(indexerID *int) (TriggerResult, error) {
	if !s.cfg.IsConfigured() {
		return TriggerResult{}, errors.New("prowlarr URL and API key must be configured")
	}

	if s.runCtx.Err() != nil {
		return TriggerResult{}, s.runCtx.Err()
	}

	if !s.tryBeginSync() {
		return TriggerResult{Started: false, AlreadyRunning: true}, nil
	}

	var targetID *int

	if indexerID != nil {
		id := *indexerID
		targetID = &id
	}

	s.wg.Add(1)

	go func() {
		defer s.wg.Done()
		defer s.endSync()

		res, syncErr := s.syncLocked(s.runCtx, targetID)
		if syncErr != nil && s.runCtx.Err() == nil {
			s.logger.Warnw("Prowlarr manual sync failed", "error", syncErr)
			return
		}

		s.logger.Infow(
			"Prowlarr manual sync complete",
			"indexersSynced", res.IndexersSynced,
			"indexersFailed", res.IndexersFailed,
			"itemsFound", res.ItemsFound,
			"imported", res.Imported,
			"failed", res.Failed,
		)
	}()

	return TriggerResult{Started: true, AlreadyRunning: false}, nil
}

func (s *service) syncLocked(ctx context.Context, onlyIndexerID *int) (SyncResult, error) {
	if !s.cfg.IsConfigured() {
		return SyncResult{}, errors.New("prowlarr URL and API key must be configured")
	}

	client, err := NewClient(s.cfg, s.httpClient)
	if err != nil {
		return SyncResult{}, err
	}

	indexers, err := client.ListIndexers(ctx)
	if err != nil {
		return SyncResult{}, err
	}

	eligible := s.filterIndexers(indexers, onlyIndexerID)
	if onlyIndexerID != nil && len(eligible) == 0 {
		return SyncResult{}, fmt.Errorf("prowlarr indexer %d not found or not eligible", *onlyIndexerID)
	}

	result := SyncResult{
		Errors: []string{},
	}

	for i, idx := range eligible {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}

		if i > 0 && s.cfg.RateLimit > 0 {
			timer := time.NewTimer(s.cfg.RateLimit)
			select {
			case <-ctx.Done():
				timer.Stop()
				return result, ctx.Err()
			case <-timer.C:
			}
		}

		found, imported, failed, syncErr := s.syncSingleIndexer(ctx, client, idx)
		result.ItemsFound += found
		result.Imported += imported
		result.Failed += failed

		if syncErr != nil {
			result.IndexersFailed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %s", idx.Name, syncErr.Error()))
		} else {
			result.IndexersSynced++
		}
	}

	return result, nil
}

func (s *service) filterIndexers(indexers []Indexer, onlyIndexerID *int) []Indexer {
	out := make([]Indexer, 0, len(indexers))

	for _, idx := range indexers {
		if !idx.Enable {
			continue
		}

		if !strings.EqualFold(strings.TrimSpace(idx.Protocol), protocolTorrent) {
			continue
		}

		if s.cfg.SkipBitmagnetSelf && IsBitmagnetSelf(idx) {
			s.logger.Debugw(
				"skipping bitmagnet self-indexer in Prowlarr",
				"indexerId",
				idx.ID,
				"name",
				idx.Name,
			)

			continue
		}

		if onlyIndexerID != nil {
			if idx.ID != *onlyIndexerID {
				continue
			}
		} else {
			if len(s.cfg.IndexerIDs) > 0 && !slices.Contains(s.cfg.IndexerIDs, idx.ID) {
				continue
			}

			if len(s.cfg.ExcludeIndexerIDs) > 0 && slices.Contains(s.cfg.ExcludeIndexerIDs, idx.ID) {
				continue
			}
		}

		out = append(out, idx)
	}

	return out
}

func (s *service) syncSingleIndexer(
	ctx context.Context,
	client *Client,
	idx Indexer,
) (itemsFound int, imported int, failed int, syncErr error) {
	now := s.now()
	slug := makeIndexerSlug(idx.Name, idx.ID)

	prevState, err := s.store.Get(ctx, idx.ID)
	if err != nil && !errors.Is(err, ErrIndexerStateNotFound) {
		return 0, 0, 0, err
	}

	state := IndexerState{
		IndexerID:     idx.ID,
		Name:          idx.Name,
		Slug:          slug,
		LastGUID:      prevState.LastGUID,
		LastPubDate:   prevState.LastPubDate,
		TotalImported: prevState.TotalImported,
		LastSyncedAt:  &now,
		UpdatedAt:     now,
	}

	rawXML, err := client.FetchIndexerRSS(ctx, idx.ID, s.cfg.Categories, s.cfg.Limit)
	if err != nil {
		errMsg := err.Error()
		state.LastError = &errMsg
		_ = s.store.Upsert(ctx, state)

		return 0, 0, 0, err
	}

	entries, err := rss.ParseFeed(rawXML)
	if err != nil {
		errMsg := err.Error()
		state.LastError = &errMsg
		_ = s.store.Upsert(ctx, state)

		return 0, 0, 0, err
	}

	newEntries := selectIncrementalEntries(entries, prevState.LastGUID, prevState.LastPubDate)
	state.LastItemCount = len(newEntries)

	if len(newEntries) == 0 {
		state.LastError = nil
		_ = s.store.Upsert(ctx, state)

		return 0, 0, 0, nil
	}

	items, buildFailed, firstErr, breakerErr := s.entriesToImportItems(ctx, client, slug, newEntries)
	if len(items) == 0 {
		errMsg := fmt.Sprintf("all %d items failed to resolve torrent metadata", buildFailed)
		if breakerErr != nil {
			errMsg = breakerErr.Error()
		} else if firstErr != nil {
			errMsg = fmt.Sprintf("%s (%s)", errMsg, firstErr.Error())
		}

		state.LastError = &errMsg
		_ = s.store.Upsert(ctx, state)

		return len(newEntries), 0, buildFailed, errors.New(errMsg)
	}

	active := s.importer.New(ctx, importer.Info{
		ID: fmt.Sprintf("prowlarr-%d-%d", idx.ID, now.Unix()),
	})

	for _, item := range items {
		if importErr := active.Import(item); importErr != nil {
			_ = active.Close()
			errMsg := importErr.Error()
			state.LastError = &errMsg
			_ = s.store.Upsert(ctx, state)

			return len(newEntries), 0, len(items) + buildFailed, importErr
		}
	}

	active.Drain()

	closeErr := active.Close()
	stats := active.Stats()

	if breakerErr == nil {
		newestGUID, newestPubDate := extractWatermark(newEntries)
		if newestGUID != "" {
			state.LastGUID = &newestGUID
		}

		if !newestPubDate.IsZero() {
			t := newestPubDate
			state.LastPubDate = &t
		}
	}

	state.TotalImported += stats.ImportedItems

	finalErr := closeErr
	if finalErr == nil {
		finalErr = breakerErr
	}

	if finalErr != nil {
		errMsg := finalErr.Error()
		state.LastError = &errMsg
	} else {
		state.LastError = nil
	}

	_ = s.store.Upsert(ctx, state)

	return len(newEntries), stats.ImportedItems, stats.FailedItems + buildFailed, finalErr
}

func (s *service) entriesToImportItems(
	ctx context.Context,
	client *Client,
	slug string,
	entries []rss.ParsedEntry,
) (items []importer.Item, failed int, firstErr error, breakerErr error) {
	items = make([]importer.Item, 0, len(entries))
	consecutiveDownloadFailures := 0
	sourceKey := "prowlarr:" + slug

	recordItemError := func(stage, title string, err error) {
		if firstErr == nil {
			firstErr = err
			s.logger.Warnw(
				"failed to resolve Prowlarr item",
				"source", sourceKey,
				"stage", stage,
				"title", title,
				"error", err,
			)
		} else {
			s.logger.Debugw(
				"failed to resolve Prowlarr item",
				"source", sourceKey,
				"stage", stage,
				"title", title,
				"error", err,
			)
		}
	}

	for i, entry := range entries {
		if ctx.Err() != nil {
			return items, failed + (len(entries) - i), firstErr, ctx.Err()
		}

		item := importer.Item{
			Source:        sourceKey,
			InfoHash:      entry.InfoHash,
			MagnetURI:     entry.MagnetURI,
			Name:          entry.Title,
			Size:          entry.Size,
			Seeders:       entry.Seeders,
			Leechers:      entry.Leechers,
			PublishedAt:   entry.PublishedAt,
			ContentType:   entry.ContentType,
			ContentSource: entry.ContentSource,
			ContentID:     entry.ContentID,
			FetchMetadata: s.cfg.FetchMetadata,
		}

		if item.InfoHash == (protocol.ID{}) && item.MagnetURI == "" && entry.TorrentURL != "" {
			dlRes, dlErr := client.DownloadTorrent(ctx, entry.TorrentURL)
			if dlErr != nil {
				failed++
				consecutiveDownloadFailures++

				recordItemError("download", entry.Title, dlErr)

				if consecutiveDownloadFailures >= maxConsecutiveDownloadFailures {
					remaining := len(entries) - i - 1
					breakerErr := fmt.Errorf(
						"aborted after %d consecutive torrent download failures (%w)",
						consecutiveDownloadFailures,
						dlErr,
					)

					return items, failed + remaining, firstErr, breakerErr
				}

				continue
			}

			if dlRes.MagnetURI != "" {
				item.MagnetURI = dlRes.MagnetURI
				consecutiveDownloadFailures = 0
			} else {
				meta, parseErr := rss.ParseTorrentBytes(dlRes.TorrentBytes)
				if parseErr != nil {
					failed++
					consecutiveDownloadFailures++

					recordItemError("parse_torrent", entry.Title, parseErr)

					if consecutiveDownloadFailures >= maxConsecutiveDownloadFailures {
						remaining := len(entries) - i - 1
						breakerErr := fmt.Errorf(
							"aborted after %d consecutive torrent download failures (%w)",
							consecutiveDownloadFailures,
							parseErr,
						)

						return items, failed + remaining, firstErr, breakerErr
					}

					continue
				}

				consecutiveDownloadFailures = 0
				item.InfoHash = meta.InfoHash

				if item.Name == "" {
					item.Name = meta.Name
				}

				if meta.Size > 0 {
					item.Size = meta.Size
				}

				item.Private = meta.Private
				item.Files = meta.Files
			}
		}

		tags := make([]string, 0, len(entry.Tags)+1)
		tags = append(tags, "prowlarr")
		tags = append(tags, entry.Tags...)
		item.Tags = tags

		if err := item.NormalizeAndValidate(); err != nil {
			failed++

			recordItemError("validate", entry.Title, err)

			continue
		}

		items = append(items, item)
	}

	return items, failed, firstErr, nil
}

func selectIncrementalEntries(
	entries []rss.ParsedEntry,
	lastGUID *string,
	lastPubDate *time.Time,
) []rss.ParsedEntry {
	out := make([]rss.ParsedEntry, 0, len(entries))

	for _, entry := range entries {
		if lastGUID != nil && *lastGUID != "" && entry.GUID == *lastGUID {
			break
		}

		if lastPubDate != nil && !entry.PublishedAt.IsZero() && !entry.PublishedAt.After(*lastPubDate) {
			break
		}

		out = append(out, entry)
	}

	return out
}

func extractWatermark(entries []rss.ParsedEntry) (string, time.Time) {
	if len(entries) == 0 {
		return "", time.Time{}
	}

	newestGUID := entries[0].GUID
	newestPubDate := entries[0].PublishedAt

	for _, entry := range entries[1:] {
		if entry.PublishedAt.After(newestPubDate) {
			newestPubDate = entry.PublishedAt

			if entry.GUID != "" {
				newestGUID = entry.GUID
			}
		}
	}

	return newestGUID, newestPubDate
}

func makeIndexerSlug(name string, id int) string {
	slug := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		return fmt.Sprintf("indexer-%d", id)
	}

	if len(slug) > maxSlugLength {
		slug = strings.TrimRight(slug[:maxSlugLength], "-")
	}

	return slug
}
