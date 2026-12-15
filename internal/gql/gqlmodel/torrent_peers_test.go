package gqlmodel

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubPeerRefresher struct {
	results []dhtcrawler.PeerRefreshResult
	err     error
}

func (*stubPeerRefresher) RefreshPeers(context.Context, protocol.ID) (dhtcrawler.PeerRefreshResult, error) {
	return dhtcrawler.PeerRefreshResult{}, nil
}

func (s *stubPeerRefresher) RefreshPeersBatch(
	context.Context,
	[]protocol.ID,
) ([]dhtcrawler.PeerRefreshResult, error) {
	return s.results, s.err
}

func TestRefreshTorrentPeers(t *testing.T) {
	t.Parallel()

	t.Run("returns error when refresher is nil", func(t *testing.T) {
		t.Parallel()

		_, err := RefreshTorrentPeers(context.Background(), nil, []protocol.ID{{0x01}})
		require.ErrorIs(t, err, errPeerRefresherUnavailable)
	})

	t.Run("maps successful and failed peer refresh results", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
		stub := &stubPeerRefresher{
			results: []dhtcrawler.PeerRefreshResult{
				{
					InfoHash:       protocol.ID{0x01},
					Seeders:        model.NewNullUint(42),
					Leechers:       model.NewNullUint(7),
					PeersUpdatedAt: &now,
				},
				{
					InfoHash: protocol.ID{0x02},
					Err:      errors.New("timeout"),
				},
			},
		}

		res, err := RefreshTorrentPeers(context.Background(), stub, []protocol.ID{{0x01}, {0x02}})
		require.NoError(t, err)
		require.Len(t, res.Items, 2)

		assert.Equal(t, uint(42), res.Items[0].Seeders.Uint)
		assert.Equal(t, uint(7), res.Items[0].Leechers.Uint)
		require.NotNil(t, res.Items[0].PeersUpdatedAt)
		assert.Equal(t, now, *res.Items[0].PeersUpdatedAt)
		assert.Nil(t, res.Items[0].Error)

		require.NotNil(t, res.Items[1].Error)
		assert.Equal(t, "timeout", *res.Items[1].Error)
	})
}
