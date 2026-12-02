package model_test

import (
	"testing"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTorrentPeersUpdatedAt(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 2, 15, 18, 30, 0, 0, time.UTC)
	t3 := time.Date(2026, 3, 20, 9, 0, 0, 0, time.UTC)

	t.Run("returns nil when no source has peer counts", func(t *testing.T) {
		t.Parallel()

		torrent := model.Torrent{
			Sources: []model.TorrentsTorrentSource{
				{Source: "dht", UpdatedAt: t1},
			},
		}

		assert.Nil(t, torrent.PeersUpdatedAt())
	})

	t.Run("returns latest updated_at among sources with peer counts", func(t *testing.T) {
		t.Parallel()

		torrent := model.Torrent{
			Sources: []model.TorrentsTorrentSource{
				{Source: "dht", Seeders: model.NewNullUint(10), UpdatedAt: t1},
				{Source: "tracker", Leechers: model.NewNullUint(3), UpdatedAt: t2},
				{Source: "import", UpdatedAt: t3},
			},
		}

		got := torrent.PeersUpdatedAt()
		require.NotNil(t, got)
		assert.Equal(t, t2, *got)
	})
}
