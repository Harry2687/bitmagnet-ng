package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bloom"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/server"
	libbloom "github.com/bits-and-blooms/bloom/v3"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm/clause"
)

const (
	peerRefreshTimeout           = 10 * time.Second
	peerRefreshQueryTimeout      = 2500 * time.Millisecond
	peerRefreshPersistTimeout    = 15 * time.Second
	peerRefreshLookupRounds      = 3
	peerRefreshAlpha             = 6
	peerRefreshMaxScrapeNodes    = 8
	peerRefreshMaxBatchSize      = 25
	peerRefreshBatchConcurrency  = 5
	peerRefreshMinInitialNodeSet = 4
	peerRefreshMinConclusive     = 4
)

var (
	errNoDHTNodesAvailable = errors.New("no DHT nodes available for peer refresh")
	errNoDHTResponse       = errors.New("no DHT nodes responded to peer refresh")
	errTooManyInfoHashes   = errors.New("too many info hashes requested for peer refresh (maximum 25)")
)

type PeerRefreshResult struct {
	InfoHash       protocol.ID
	Seeders        model.NullUint
	Leechers       model.NullUint
	PeersUpdatedAt *time.Time
	Err            error
}

type PeerRefresher interface {
	RefreshPeers(ctx context.Context, infoHash protocol.ID) (PeerRefreshResult, error)
	RefreshPeersBatch(ctx context.Context, infoHashes []protocol.ID) ([]PeerRefreshResult, error)
}

type PeerRefresherParams struct {
	fx.In
	Config       Config
	ServerConfig server.Config
	KTable       ktable.Table
	Client       lazy.Lazy[client.Client]
	Dao          lazy.Lazy[*dao.Query]
	Logger       *zap.SugaredLogger
}

func NewPeerRefresher(params PeerRefresherParams) PeerRefresher {
	allowIPv6 := false

	listenAddr, listenErr := params.ServerConfig.ListenAddr()
	if listenErr == nil && listenAddr.Is6() {
		allowIPv6 = true
	}

	return &peerRefresher{
		kTable:            params.KTable,
		client:            params.Client,
		dao:               params.Dao,
		bootstrapNodes:    params.Config.BootstrapNodes,
		bootstrapResolver: newBootstrapResolver(allowIPv6),
		allowIPv6:         allowIPv6,
		sem:               make(chan struct{}, peerRefreshBatchConcurrency),
		logger:            params.Logger.Named("peer_refresher"),
		now:               time.Now,
	}
}

type peerPersistFunc func(
	ctx context.Context,
	infoHash protocol.ID,
	seeders, leechers uint,
	updatedAt time.Time,
) error

type peerRefresher struct {
	kTable            ktable.Table
	client            lazy.Lazy[client.Client]
	dao               lazy.Lazy[*dao.Query]
	bootstrapNodes    []string
	bootstrapResolver *bootstrapResolver
	allowIPv6         bool
	sem               chan struct{}
	sf                singleflight.Group
	logger            *zap.SugaredLogger
	now               func() time.Time
	persistFn         peerPersistFunc
}

func (p *peerRefresher) RefreshPeersBatch(
	ctx context.Context,
	infoHashes []protocol.ID,
) ([]PeerRefreshResult, error) {
	if len(infoHashes) > peerRefreshMaxBatchSize {
		return nil, errTooManyInfoHashes
	}

	results := make([]PeerRefreshResult, len(infoHashes))
	if len(infoHashes) == 0 {
		return results, nil
	}

	var wg sync.WaitGroup

	for i, hash := range infoHashes {
		wg.Add(1)

		go func(idx int, ih protocol.ID) {
			defer wg.Done()

			res, err := p.RefreshPeers(ctx, ih)
			if err != nil {
				res.InfoHash = ih
				res.Err = err
			}

			results[idx] = res
		}(i, hash)
	}

	wg.Wait()

	return results, nil
}

func (p *peerRefresher) RefreshPeers(ctx context.Context, infoHash protocol.ID) (PeerRefreshResult, error) {
	val, err, _ := p.sf.Do(infoHash.String(), func() (any, error) {
		if p.sem != nil {
			select {
			case p.sem <- struct{}{}:
				defer func() { <-p.sem }()
			case <-ctx.Done():
				return PeerRefreshResult{InfoHash: infoHash}, ctx.Err()
			}
		}

		lookupCtx, cancel := context.WithTimeout(ctx, peerRefreshTimeout)
		defer cancel()

		cl, err := p.client.Get()
		if err != nil {
			return PeerRefreshResult{InfoHash: infoHash}, err
		}

		seeders, leechers, scrapeErr := p.lookupAndScrape(lookupCtx, cl, infoHash)
		if scrapeErr != nil {
			return PeerRefreshResult{InfoHash: infoHash}, scrapeErr
		}

		updatedAt := p.now().UTC()
		persist := p.persistFn

		if persist == nil {
			persist = p.persistCounts
		}

		persistCtx, persistCancel := context.WithTimeout(ctx, peerRefreshPersistTimeout)
		defer persistCancel()

		if persistErr := persist(persistCtx, infoHash, seeders, leechers, updatedAt); persistErr != nil {
			return PeerRefreshResult{InfoHash: infoHash}, persistErr
		}

		return PeerRefreshResult{
			InfoHash:       infoHash,
			Seeders:        model.NewNullUint(seeders),
			Leechers:       model.NewNullUint(leechers),
			PeersUpdatedAt: &updatedAt,
		}, nil
	})
	if err != nil {
		return PeerRefreshResult{InfoHash: infoHash}, err
	}

	return val.(PeerRefreshResult), nil
}

type lookupCandidate struct {
	id      protocol.ID
	hasID   bool
	addr    netip.AddrPort
	queried bool
}

func (p *peerRefresher) lookupAndScrape(
	ctx context.Context,
	cl client.Client,
	infoHash protocol.ID,
) (seeders, leechers uint, err error) {
	candidates := make(map[netip.AddrPort]*lookupCandidate)

	addCandidate := func(id protocol.ID, hasID bool, addr netip.AddrPort) {
		if !addr.IsValid() || addr.Port() == 0 {
			return
		}

		ip := addr.Addr().Unmap()
		if !p.allowIPv6 && ip.Is6() {
			return
		}

		unmapped := netip.AddrPortFrom(ip, addr.Port())

		existing, ok := candidates[unmapped]
		if !ok {
			candidates[unmapped] = &lookupCandidate{id: id, hasID: hasID, addr: unmapped}
			return
		}

		if hasID && !existing.hasID {
			existing.id = id
			existing.hasID = true
		}
	}

	if p.kTable != nil {
		for _, node := range p.kTable.GetClosestNodes(infoHash) {
			addCandidate(node.ID(), node.ID() != (protocol.ID{}), node.Addr())
		}
	}

	if len(candidates) < peerRefreshMinInitialNodeSet && p.bootstrapResolver != nil {
		for _, rawAddr := range p.bootstrapNodes {
			addrs, resolveErr := p.bootstrapResolver.resolve(ctx, rawAddr)
			if resolveErr != nil {
				continue
			}

			for _, addr := range addrs {
				addCandidate(protocol.ID{}, false, addr)
			}
		}
	}

	if len(candidates) == 0 {
		return 0, 0, errNoDHTNodesAvailable
	}

	responded := make(map[netip.AddrPort]protocol.ID)
	uniquePeers := make(map[netip.AddrPort]struct{})

	var mu sync.Mutex

	for range peerRefreshLookupRounds {
		batch := nextUnqueriedCandidates(candidates, infoHash, peerRefreshAlpha)
		if len(batch) == 0 {
			break
		}

		var wg sync.WaitGroup

		for _, cand := range batch {
			cand.queried = true

			wg.Add(1)

			go func(c *lookupCandidate) {
				defer wg.Done()

				qCtx, cancel := context.WithTimeout(ctx, peerRefreshQueryTimeout)
				defer cancel()

				res, qErr := cl.GetPeers(qCtx, c.addr, infoHash)
				if qErr != nil {
					return
				}

				if p.kTable != nil && res.ID != (protocol.ID{}) {
					p.kTable.BatchCommand(ktable.PutNode{
						ID:      res.ID,
						Addr:    c.addr,
						Options: []ktable.NodeOption{ktable.NodeResponded()},
					})
				}

				mu.Lock()
				defer mu.Unlock()

				responded[c.addr] = res.ID

				for _, peer := range res.Values {
					uniquePeers[peer] = struct{}{}
				}

				for _, n := range res.Nodes {
					addCandidate(n.ID, n.ID != (protocol.ID{}), n.Addr)
				}
			}(cand)
		}

		wg.Wait()
	}

	if len(responded) == 0 {
		return 0, 0, errNoDHTResponse
	}

	scrapeTargets := closestRespondedNodes(responded, infoHash, peerRefreshMaxScrapeNodes)

	var (
		scrapeMu      sync.Mutex
		mergedSeeders *libbloom.BloomFilter
		mergedPeers   *libbloom.BloomFilter
		scrapeCount   int
		scrapeWG      sync.WaitGroup
	)

	for _, addr := range scrapeTargets {
		scrapeWG.Add(1)

		go func(target netip.AddrPort) {
			defer scrapeWG.Done()

			qCtx, cancel := context.WithTimeout(ctx, peerRefreshQueryTimeout)
			defer cancel()

			res, qErr := cl.GetPeersScrape(qCtx, target, infoHash)
			if qErr != nil {
				return
			}

			scrapeMu.Lock()
			defer scrapeMu.Unlock()

			if mergedSeeders == nil {
				bfS := res.BfSeeders
				bfP := res.BfPeers
				mergedSeeders = &bfS
				mergedPeers = &bfP
			} else {
				_ = mergedSeeders.Merge(&res.BfSeeders)
				_ = mergedPeers.Merge(&res.BfPeers)
			}

			scrapeCount++
		}(addr)
	}

	scrapeWG.Wait()

	if scrapeCount > 0 && mergedSeeders != nil && mergedPeers != nil {
		return bloom.SafeApproximatedSize(mergedSeeders), bloom.SafeApproximatedSize(mergedPeers), nil
	}

	if len(uniquePeers) == 0 && len(responded) < peerRefreshMinConclusive {
		return 0, 0, errNoDHTResponse
	}

	return 0, uint(len(uniquePeers)), nil
}

func (p *peerRefresher) persistCounts(
	ctx context.Context,
	infoHash protocol.ID,
	seeders, leechers uint,
	updatedAt time.Time,
) error {
	d, err := p.dao.Get()
	if err != nil {
		return err
	}

	return d.Transaction(func(tx *dao.Query) error {
		existing, findErr := existingTorrentLockQuery(ctx, tx, infoHash).Find()
		if findErr != nil {
			return findErr
		}

		if len(existing) == 0 {
			return nil
		}

		src := model.TorrentsTorrentSource{
			Source:    torrentSourceDHT,
			InfoHash:  infoHash,
			Seeders:   model.NewNullUint(seeders),
			Leechers:  model.NewNullUint(leechers),
			CreatedAt: updatedAt,
			UpdatedAt: updatedAt,
		}

		if upsertErr := tx.TorrentsTorrentSource.WithContext(ctx).Clauses(
			clause.OnConflict{
				Columns: []clause.Column{
					{Name: string(tx.TorrentsTorrentSource.InfoHash.ColumnName())},
					{Name: string(tx.TorrentsTorrentSource.Source.ColumnName())},
				},
				DoUpdates: clause.Assignments(map[string]any{
					string(tx.TorrentsTorrentSource.Seeders.ColumnName()):   src.Seeders,
					string(tx.TorrentsTorrentSource.Leechers.ColumnName()):  src.Leechers,
					string(tx.TorrentsTorrentSource.UpdatedAt.ColumnName()): updatedAt,
				}),
			},
		).Create(&src); upsertErr != nil {
			return upsertErr
		}

		// Recompute max seeders/leechers across all sources for this info_hash
		// and sync to denormalized torrent_contents columns.
		sources, findErr := tx.TorrentsTorrentSource.WithContext(ctx).
			Where(tx.TorrentsTorrentSource.InfoHash.Eq(infoHash)).
			Find()
		if findErr != nil {
			return findErr
		}

		var (
			maxSeeders  model.NullUint
			maxLeechers model.NullUint
		)

		for _, s := range sources {
			if s.Seeders.Valid && (!maxSeeders.Valid || s.Seeders.Uint > maxSeeders.Uint) {
				maxSeeders = s.Seeders
			}

			if s.Leechers.Valid && (!maxLeechers.Valid || s.Leechers.Uint > maxLeechers.Uint) {
				maxLeechers = s.Leechers
			}
		}

		_, updateErr := tx.TorrentContent.WithContext(ctx).
			Where(tx.TorrentContent.InfoHash.Eq(infoHash)).
			Updates(map[string]any{
				string(tx.TorrentContent.Seeders.ColumnName()):  maxSeeders,
				string(tx.TorrentContent.Leechers.ColumnName()): maxLeechers,
			})

		return updateErr
	})
}

func nextUnqueriedCandidates(
	candidates map[netip.AddrPort]*lookupCandidate,
	target protocol.ID,
	limit int,
) []*lookupCandidate {
	unqueried := make([]*lookupCandidate, 0, len(candidates))

	for _, c := range candidates {
		if !c.queried {
			unqueried = append(unqueried, c)
		}
	}

	sort.Slice(unqueried, func(i, j int) bool {
		if unqueried[i].hasID != unqueried[j].hasID {
			return unqueried[i].hasID
		}

		if unqueried[i].hasID {
			return xorDistanceLess(unqueried[i].id, unqueried[j].id, target)
		}

		return unqueried[i].addr.String() < unqueried[j].addr.String()
	})

	if len(unqueried) > limit {
		return unqueried[:limit]
	}

	return unqueried
}

func closestRespondedNodes(
	responded map[netip.AddrPort]protocol.ID,
	target protocol.ID,
	limit int,
) []netip.AddrPort {
	type entry struct {
		addr netip.AddrPort
		id   protocol.ID
	}

	entries := make([]entry, 0, len(responded))

	for addr, id := range responded {
		entries = append(entries, entry{addr: addr, id: id})
	}

	sort.Slice(entries, func(i, j int) bool {
		return xorDistanceLess(entries[i].id, entries[j].id, target)
	})

	if len(entries) > limit {
		entries = entries[:limit]
	}

	addrs := make([]netip.AddrPort, len(entries))

	for i, e := range entries {
		addrs[i] = e.addr
	}

	return addrs
}

func xorDistanceLess(a, b, target protocol.ID) bool {
	for i := range target {
		da := a[i] ^ target[i]
		db := b[i] ^ target[i]

		if da != db {
			return da < db
		}
	}

	return false
}
