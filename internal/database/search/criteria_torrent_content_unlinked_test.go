package search

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestTorrentContentUnlinkedAndTypeOrUnknownCriteria(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: noopConnPool{},
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)

	unlinkedSQL := renderCriteriaSQL(t, db, TorrentContentUnlinkedCriteria())
	assert.Contains(t, unlinkedSQL, `"torrent_contents"."content_id" IS NULL`)

	typeOrUnknownSQL := renderCriteriaSQL(t, db, TorrentContentTypeOrUnknownCriteria(model.ContentTypeMovie))
	assert.Contains(t, typeOrUnknownSQL, `"torrent_contents"."content_type" = 'movie'`)
	assert.Contains(t, typeOrUnknownSQL, `"torrent_contents"."content_type" IS NULL`)
	assert.Contains(t, typeOrUnknownSQL, " OR ")

	emptySQL := renderCriteriaSQL(t, db, TorrentContentTypeOrUnknownCriteria())
	assert.NotContains(t, emptySQL, "WHERE")
}
