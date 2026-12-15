package processor

import (
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/fts"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
)

func TestTorrentContentMatches(t *testing.T) {
	t.Parallel()

	hash := protocol.ID{0x12}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	base := model.TorrentContent{
		InfoHash:    hash,
		ContentType: model.NewNullContentType(model.ContentTypeMovie),
		Languages:   model.Languages{},
		Episodes:    model.Episodes{},
		PublishedAt: now,
		Size:        1024,
		Tsv:         fts.Tsvector{"test": {}},
	}
	base.ID = base.InferID()

	other := base
	other.Languages = nil
	other.Episodes = nil
	other.Tsv = fts.Tsvector{"test": {}}

	assert.True(t, torrentContentMatches(base, other))

	other.Size = 2048
	assert.False(t, torrentContentMatches(base, other))
}
