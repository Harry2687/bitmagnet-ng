package model_test

import (
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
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

func TestTorrentFileSearchStringsUTF8(t *testing.T) {
	t.Parallel()

	torrent := model.Torrent{
		Name: "Sample Release",
		Files: []model.TorrentFile{
			{Path: "Season 1/café_résumé_€01.mkv"},
			{Path: "Season 1/café_résumé_€02.mkv"},
		},
	}

	tc := model.TorrentContent{
		Torrent: torrent,
	}
	tc.UpdateTsv()
	require.NotEmpty(t, tc.Tsv)

	for token := range tc.Tsv {
		assert.True(t, utf8.ValidString(token), "invalid UTF-8 token produced: %q", token)
	}
}
