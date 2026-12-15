package gqlmodel

import (
	"context"
	"errors"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

var errPeerRefresherUnavailable = errors.New("DHT peer refresher is not available")

type TorrentPeersRefreshItem struct {
	InfoHash       protocol.ID
	Seeders        model.NullUint
	Leechers       model.NullUint
	PeersUpdatedAt *time.Time
	Error          *string
}

type TorrentPeersRefreshResult struct {
	Items []TorrentPeersRefreshItem
}

func RefreshTorrentPeers(
	ctx context.Context,
	refresher dhtcrawler.PeerRefresher,
	infoHashes []protocol.ID,
) (TorrentPeersRefreshResult, error) {
	if refresher == nil {
		return TorrentPeersRefreshResult{}, errPeerRefresherUnavailable
	}

	results, err := refresher.RefreshPeersBatch(ctx, infoHashes)
	if err != nil {
		return TorrentPeersRefreshResult{}, err
	}

	items := make([]TorrentPeersRefreshItem, len(results))

	for i, r := range results {
		item := TorrentPeersRefreshItem{
			InfoHash:       r.InfoHash,
			Seeders:        r.Seeders,
			Leechers:       r.Leechers,
			PeersUpdatedAt: r.PeersUpdatedAt,
		}

		if r.Err != nil {
			msg := r.Err.Error()
			item.Error = &msg
		}

		items[i] = item
	}

	return TorrentPeersRefreshResult{Items: items}, nil
}
