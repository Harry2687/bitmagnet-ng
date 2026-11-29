package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"sync"

	"github.com/bitmagnet-io/bitmagnet/internal/protocol"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/metainfo/metainforequester"
)

const maxMetaInfoPeerConcurrency = 4

func (c *crawler) runRequestMetaInfo(ctx context.Context) {
	_ = c.requestMetaInfo.Run(ctx, func(req infoHashWithPeers) {
		mi, reqErr := c.doRequestMetaInfo(ctx, req.infoHash, req.peers)
		if reqErr != nil {
			return
		}
		select {
		case <-ctx.Done():
		case c.persistTorrents.In() <- infoHashWithMetaInfo{
			nodeHasPeersForHash: req.nodeHasPeersForHash,
			metaInfo:            mi.Info,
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

	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	workerCount := min(len(peers), maxMetaInfoPeerConcurrency)
	peerCh := make(chan netip.AddrPort, len(peers))

	for _, p := range peers {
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

	recordErr := func(err error) {
		mu.Lock()
		defer mu.Unlock()

		errs = append(errs, err)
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
					recordErr(err)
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
				_ = c.blockingManager.Block(ctx, []protocol.ID{hash}, false)
			}

			return metainforequester.Response{}, banErr
		}
	}

	return winner, nil
}
