package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
)

const (
	maxMetaInfoPeerConcurrency = 4
	defaultMetaInfoTimeout     = 15 * time.Second
)

var errAllPeersRecentlyFailed = errors.New("all candidate peers recently failed metadata fetch")

func (c *crawler) runRequestMetaInfo(ctx context.Context) {
	_ = c.requestMetaInfo.Run(ctx, func(req infoHashWithPeers) {
		budget := c.metaInfoTimeout
		if budget <= 0 {
			budget = defaultMetaInfoTimeout
		}

		torrentCtx, cancel := context.WithTimeout(ctx, budget)
		defer cancel()

		mi, reqErr := c.doRequestMetaInfo(torrentCtx, req.infoHash, req.peers)
		if reqErr != nil {
			return
		}

		// Opportunistically scrape within the same unified per-torrent timeout budget
		// if we have a DHT node address and remaining time. Attach the result to the
		// torrent persistence payload so it is persisted atomically with the parent row.
		var scrape *infoHashWithScrape

		if req.node.IsValid() && req.node.Port() > 0 && torrentCtx.Err() == nil && c.client != nil {
			if pfh, scrapeErr := c.requestScrape(torrentCtx, req.nodeHasPeersForHash); scrapeErr == nil {
				scrape = &pfh
			}
		}

		select {
		case <-ctx.Done():
		case c.persistTorrents.In() <- infoHashWithMetaInfo{
			nodeHasPeersForHash: req.nodeHasPeersForHash,
			metaInfo:            mi.Info,
			scrape:              scrape,
		}:
		}
	})
}

func (c *crawler) doRequestMetaInfo(
	ctx context.Context,
	hash protocol.ID,
	peers []netip.AddrPort,
) (metainforequester.Response, error) {
	if len(peers) == 0 {
		return metainforequester.Response{}, errors.New("no peers provided")
	}

	filteredPeers := make([]netip.AddrPort, 0, len(peers))
	seenPeers := make(map[netip.AddrPort]struct{}, len(peers))

	for _, rawPeer := range peers {
		p := canonicalPeerAddr(rawPeer)
		if !p.IsValid() || p.Port() == 0 {
			continue
		}

		if _, dup := seenPeers[p]; dup {
			continue
		}

		seenPeers[p] = struct{}{}

		if c.failedPeers != nil && c.failedPeers.contains(p) {
			continue
		}

		filteredPeers = append(filteredPeers, p)
	}

	if len(filteredPeers) == 0 {
		return metainforequester.Response{}, errAllPeersRecentlyFailed
	}

	budget := c.metaInfoTimeout
	if budget <= 0 {
		budget = defaultMetaInfoTimeout
	}

	fetchCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	workerCount := min(len(filteredPeers), maxMetaInfoPeerConcurrency)
	peerCh := make(chan netip.AddrPort, len(filteredPeers))

	for _, p := range filteredPeers {
		peerCh <- p
	}

	close(peerCh)

	var (
		mu       sync.Mutex
		errs     []error
		winner   metainforequester.Response
		gotValid bool
		wg       sync.WaitGroup
	)

	recordErr := func(peer netip.AddrPort, err error) {
		mu.Lock()
		won := gotValid

		errs = append(errs, err)

		mu.Unlock()

		// Do not penalize a peer when its attempt was canceled because another peer won
		// or the parent crawler context is shutting down.
		if !won && ctx.Err() == nil && !errors.Is(err, context.Canceled) && c.failedPeers != nil {
			c.failedPeers.add(peer)
		}
	}

	recordWinner := func(res metainforequester.Response) {
		mu.Lock()
		defer mu.Unlock()

		if !gotValid {
			winner = res
			gotValid = true

			cancel()
		}
	}

	for range workerCount {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for p := range peerCh {
				if fetchCtx.Err() != nil {
					return
				}

				res, err := c.metainfoRequester.Request(fetchCtx, hash, p)
				if err != nil {
					recordErr(p, err)
					continue
				}

				recordWinner(res)

				return
			}
		}()
	}

	wg.Wait()

	if !gotValid {
		return metainforequester.Response{}, errors.Join(errs...)
	}

	if c.banningChecker != nil {
		if banErr := c.banningChecker.Check(winner.Info); banErr != nil {
			if c.blockingManager != nil {
				blockCtx, blockCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)

				blockErr := c.blockingManager.Block(blockCtx, []protocol.ID{hash}, false)
				if blockErr != nil && c.logger != nil {
					c.logger.Debugw(
						"failed to block banned torrent",
						"info_hash", hash,
						"error", blockErr,
					)
				}

				blockCancel()
			}

			return metainforequester.Response{}, banErr
		}
	}

	return winner, nil
}
