package dhtcrawler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/server"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/banning"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/handler"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	FetchMetadataQueueName         = "fetch_metadata"
	metadataFetchDefaultRetries    = 3
	metadataFetchDefaultPriority   = 15
	metadataFetchLookupTimeout     = 15 * time.Second
	metadataFetchQueryTimeout      = 2500 * time.Millisecond
	metadataFetchLookupRounds      = 3
	metadataFetchAlpha             = 6
	metadataFetchMaxPeersToTry     = 12
	metadataFetchHandlerTimeout    = 45 * time.Second
	metadataFetchCleanupTimeout    = 5 * time.Second
	metadataFetchHandlerConcurrent = 4
)

var (
	errNoMetadataPeersFound = errors.New("no peers discovered for infohash")
	errMetadataFetchFailed  = errors.New("failed to fetch BEP 9 metadata from discovered peers")
)

type FetchMetadataParams struct {
	InfoHash protocol.ID `json:"info_hash"`
	BatchID  string      `json:"batch_id,omitempty"`
}

func NewFetchMetadataQueueJob(params FetchMetadataParams, opts ...model.QueueJobOption) (model.QueueJob, error) {
	allOpts := make([]model.QueueJobOption, 0, 2+len(opts))
	allOpts = append(
		allOpts,
		model.QueueJobMaxRetries(metadataFetchDefaultRetries),
		model.QueueJobPriority(metadataFetchDefaultPriority),
	)
	allOpts = append(allOpts, opts...)

	return model.NewQueueJob(FetchMetadataQueueName, params, allOpts...)
}

type MetadataFetcher interface {
	FetchMetadata(ctx context.Context, params FetchMetadataParams, isFinalAttempt bool) error
}

type MetadataFetcherParams struct {
	fx.In
	Config            Config
	ServerConfig      server.Config
	KTable            ktable.Table
	Client            lazy.Lazy[client.Client]
	MetainfoRequester metainforequester.Requester
	BanningChecker    banning.Checker `optional:"true"`
	Dao               lazy.Lazy[*dao.Query]
	DB                lazy.Lazy[*gorm.DB]
	Logger            *zap.SugaredLogger
}

func NewMetadataFetcher(params MetadataFetcherParams) MetadataFetcher {
	allowIPv6 := false

	listenAddr, listenErr := params.ServerConfig.ListenAddr()
	if listenErr == nil && listenAddr.Is6() {
		allowIPv6 = true
	}

	return &metadataFetcher{
		kTable:             params.KTable,
		client:             params.Client,
		metainfoRequester:  params.MetainfoRequester,
		banningChecker:     params.BanningChecker,
		dao:                params.Dao,
		db:                 params.DB,
		bootstrapNodes:     params.Config.BootstrapNodes,
		bootstrapResolver:  newBootstrapResolver(allowIPv6),
		allowIPv6:          allowIPv6,
		savePieces:         params.Config.SavePieces,
		saveFilesThreshold: params.Config.SaveFilesThreshold,
		logger:             params.Logger.Named("metadata_fetcher"),
	}
}

type FetchMetadataHandlerParams struct {
	fx.In
	Fetcher MetadataFetcher
}

type FetchMetadataHandlerResult struct {
	fx.Out
	Handler lazy.Lazy[handler.Handler] `group:"queue_handlers"`
}

func NewFetchMetadataQueueHandler(params FetchMetadataHandlerParams) FetchMetadataHandlerResult {
	return FetchMetadataHandlerResult{
		Handler: lazy.New(func() (handler.Handler, error) {
			return handler.New(
				FetchMetadataQueueName,
				func(ctx context.Context, job model.QueueJob) error {
					var msg FetchMetadataParams
					if err := json.Unmarshal([]byte(job.Payload), &msg); err != nil {
						return err
					}

					isFinalAttempt := job.Retries >= job.MaxRetries

					return params.Fetcher.FetchMetadata(ctx, msg, isFinalAttempt)
				},
				handler.JobTimeout(metadataFetchHandlerTimeout),
				handler.Concurrency(metadataFetchHandlerConcurrent),
				handler.TransientTimeouts(),
			), nil
		}),
	}
}

type metadataFetcher struct {
	kTable             ktable.Table
	client             lazy.Lazy[client.Client]
	metainfoRequester  metainforequester.Requester
	banningChecker     banning.Checker
	dao                lazy.Lazy[*dao.Query]
	db                 lazy.Lazy[*gorm.DB]
	bootstrapNodes     []string
	bootstrapResolver  *bootstrapResolver
	allowIPv6          bool
	savePieces         bool
	saveFilesThreshold uint
	logger             *zap.SugaredLogger

	// Test seams.
	persistFn          func(ctx context.Context, t model.Torrent, batchID string) error
	fallbackClassifyFn func(ctx context.Context, infoHash protocol.ID, batchID string) error
}

func (f *metadataFetcher) FetchMetadata(
	ctx context.Context,
	params FetchMetadataParams,
	isFinalAttempt bool,
) error {
	info, fetchErr := f.fetchInfoFromDHT(ctx, params.InfoHash)
	if fetchErr != nil {
		if isFinalAttempt {
			if fallbackErr := f.enqueueFallbackClassify(
				ctx,
				params.InfoHash,
				params.BatchID,
			); fallbackErr != nil {
				f.logger.Debugw(
					"metadata fallback classify failed",
					"infoHash",
					params.InfoHash,
					"error",
					fallbackErr,
				)
			}
		}

		if isTransientMetadataFetchError(fetchErr) {
			return handler.Transient(fetchErr)
		}

		return fetchErr
	}

	if f.isBanned(info) {
		f.decrementBatchPending(ctx, params.BatchID)
		return nil
	}

	torrentModel, err := createTorrentModel(params.InfoHash, info, f.savePieces, f.saveFilesThreshold)
	if err != nil {
		return fmt.Errorf("create torrent model from metadata: %w", err)
	}

	if f.persistFn != nil {
		return f.persistFn(ctx, torrentModel, params.BatchID)
	}

	return f.persistFetchedMetadata(ctx, torrentModel, params.BatchID)
}

func (f *metadataFetcher) fetchInfoFromDHT(ctx context.Context, infoHash protocol.ID) (metainfo.Info, error) {
	cl, err := f.client.Get()
	if err != nil {
		return metainfo.Info{}, err
	}

	if f.metainfoRequester == nil {
		return metainfo.Info{}, errors.New("metainfo requester unavailable")
	}

	req := f.metainfoRequester

	lookupCtx, cancel := context.WithTimeout(ctx, metadataFetchLookupTimeout)
	defer cancel()

	peers, err := f.discoverPeers(lookupCtx, cl, infoHash)
	if err != nil {
		return metainfo.Info{}, err
	}

	if len(peers) == 0 {
		return metainfo.Info{}, errNoMetadataPeersFound
	}

	limit := min(len(peers), metadataFetchMaxPeersToTry)

	var lastErr error

	for _, peer := range peers[:limit] {
		resp, reqErr := req.Request(ctx, infoHash, peer)
		if reqErr == nil {
			return resp.Info, nil
		}

		lastErr = reqErr
	}

	if lastErr != nil {
		return metainfo.Info{}, fmt.Errorf("%w: %w", errMetadataFetchFailed, lastErr)
	}

	return metainfo.Info{}, errMetadataFetchFailed
}

func (f *metadataFetcher) discoverPeers(
	ctx context.Context,
	cl client.Client,
	infoHash protocol.ID,
) ([]netip.AddrPort, error) {
	candidates := make(map[netip.AddrPort]*lookupCandidate)

	addCandidate := func(id protocol.ID, hasID bool, addr netip.AddrPort) {
		if !addr.IsValid() || addr.Port() == 0 {
			return
		}

		ip := addr.Addr().Unmap()
		if !f.allowIPv6 && ip.Is6() {
			return
		}

		unmapped := netip.AddrPortFrom(ip, addr.Port())
		if _, exists := candidates[unmapped]; !exists {
			candidates[unmapped] = &lookupCandidate{id: id, hasID: hasID, addr: unmapped}
		}
	}

	if f.kTable != nil {
		for _, node := range f.kTable.GetClosestNodes(infoHash) {
			addCandidate(node.ID(), node.ID() != (protocol.ID{}), node.Addr())
		}
	}

	if len(candidates) < peerRefreshMinInitialNodeSet && f.bootstrapResolver != nil {
		for _, rawAddr := range f.bootstrapNodes {
			addrs, resolveErr := f.bootstrapResolver.resolve(ctx, rawAddr)
			if resolveErr != nil {
				continue
			}

			for _, addr := range addrs {
				addCandidate(protocol.ID{}, false, addr)
			}
		}
	}

	if len(candidates) == 0 {
		return nil, errNoDHTNodesAvailable
	}

	uniquePeers := make(map[netip.AddrPort]struct{})

	var mu sync.Mutex

	for range metadataFetchLookupRounds {
		batch := nextUnqueriedCandidates(candidates, infoHash, metadataFetchAlpha)
		if len(batch) == 0 {
			break
		}

		var wg sync.WaitGroup

		for _, cand := range batch {
			cand.queried = true

			wg.Add(1)

			go func(c *lookupCandidate) {
				defer wg.Done()

				qCtx, cancel := context.WithTimeout(ctx, metadataFetchQueryTimeout)
				defer cancel()

				res, qErr := cl.GetPeers(qCtx, c.addr, infoHash)
				if qErr != nil {
					return
				}

				if f.kTable != nil && res.ID != (protocol.ID{}) {
					f.kTable.BatchCommand(ktable.PutNode{
						ID:      res.ID,
						Addr:    c.addr,
						Options: []ktable.NodeOption{ktable.NodeResponded()},
					})
				}

				mu.Lock()
				defer mu.Unlock()

				for _, peer := range res.Values {
					uniquePeers[peer] = struct{}{}
				}

				for _, n := range res.Nodes {
					addCandidate(n.ID, n.ID != (protocol.ID{}), n.Addr)
				}
			}(cand)
		}

		wg.Wait()

		if len(uniquePeers) >= metadataFetchMaxPeersToTry {
			break
		}
	}

	peers := make([]netip.AddrPort, 0, len(uniquePeers))
	for peer := range uniquePeers {
		peers = append(peers, peer)
	}

	return peers, nil
}

func (f *metadataFetcher) persistFetchedMetadata(
	ctx context.Context,
	t model.Torrent,
	batchID string,
) error {
	d, err := f.dao.Get()
	if err != nil {
		return err
	}

	files := make([]*model.TorrentFile, 0, len(t.Files))

	for i := range t.Files {
		fileCopy := t.Files[i]
		files = append(files, &fileCopy)
	}

	pieces := t.Pieces
	t.Files = nil
	t.Pieces = model.TorrentPieces{}

	job, err := processor.NewQueueJob(processor.MessageParams{
		InfoHashes: []protocol.ID{t.InfoHash},
	}, model.QueueJobPriority(20))
	if err != nil {
		return err
	}

	persistErr := d.Transaction(func(tx *dao.Query) error {
		if err := tx.WithContext(ctx).Torrent.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: string(d.Torrent.InfoHash.ColumnName())}},
			DoUpdates: clause.AssignmentColumns([]string{
				string(d.Torrent.Name.ColumnName()),
				string(d.Torrent.Size.ColumnName()),
				string(d.Torrent.Private.ColumnName()),
				string(d.Torrent.FilesStatus.ColumnName()),
				string(d.Torrent.FilesCount.ColumnName()),
				string(d.Torrent.UpdatedAt.ColumnName()),
			}),
		}).Create(&t); err != nil {
			return err
		}

		if len(files) > 0 {
			if err := tx.WithContext(ctx).TorrentFile.Clauses(clause.OnConflict{
				DoNothing: true,
			}).CreateInBatches(files, 100); err != nil {
				return err
			}
		}

		if f.savePieces && len(pieces.Pieces) > 0 {
			if err := tx.WithContext(ctx).TorrentPieces.Clauses(clause.OnConflict{
				DoNothing: true,
			}).Create(&pieces); err != nil {
				return err
			}
		}

		return tx.WithContext(ctx).QueueJob.Clauses(clause.OnConflict{
			DoNothing: true,
		}).Create(&job)
	})
	if persistErr != nil {
		return persistErr
	}

	f.decrementBatchPending(ctx, batchID)

	return nil
}

func (f *metadataFetcher) enqueueFallbackClassify(
	ctx context.Context,
	infoHash protocol.ID,
	batchID string,
) error {
	fallbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), metadataFetchCleanupTimeout)
	defer cancel()

	if f.fallbackClassifyFn != nil {
		return f.fallbackClassifyFn(fallbackCtx, infoHash, batchID)
	}

	d, err := f.dao.Get()
	if err != nil {
		return err
	}

	existing, err := d.WithContext(fallbackCtx).Torrent.Where(d.Torrent.InfoHash.Eq(infoHash)).First()
	if err != nil {
		f.decrementBatchPending(fallbackCtx, batchID)
		return err
	}

	if existing.Name != "" {
		job, jobErr := processor.NewQueueJob(processor.MessageParams{
			InfoHashes: []protocol.ID{infoHash},
		}, model.QueueJobPriority(20))
		if jobErr != nil {
			return jobErr
		}

		if createErr := d.WithContext(fallbackCtx).QueueJob.Clauses(clause.OnConflict{
			DoNothing: true,
		}).Create(&job); createErr != nil {
			return createErr
		}
	}

	f.decrementBatchPending(fallbackCtx, batchID)

	return nil
}

func isTransientMetadataFetchError(err error) bool {
	if errors.Is(err, errNoMetadataPeersFound) ||
		errors.Is(err, errMetadataFetchFailed) ||
		errors.Is(err, errNoDHTNodesAvailable) ||
		errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	var netErr net.Error

	return errors.As(err, &netErr)
}

func (f *metadataFetcher) isBanned(info metainfo.Info) bool {
	return f.banningChecker != nil && f.banningChecker.Check(info) != nil
}

func (f *metadataFetcher) decrementBatchPending(ctx context.Context, batchID string) {
	if batchID == "" || f.db == nil {
		return
	}

	db, err := f.db.Get()
	if err != nil || db == nil {
		return
	}

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), metadataFetchCleanupTimeout)
	defer cancel()

	_ = db.WithContext(cleanupCtx).Exec(
		"UPDATE import_batches SET metadata_pending = GREATEST(metadata_pending - 1, 0), "+
			"updated_at = now() WHERE id = ?",
		batchID,
	).Error
}
