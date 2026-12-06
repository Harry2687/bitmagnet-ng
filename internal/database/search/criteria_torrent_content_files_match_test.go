package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestEscapeLikePattern(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "%subtitle%", escapeLikePattern("subtitle"))
	assert.Equal(t, `%100\%\_test\\x%`, escapeLikePattern(`100%_test\x`))
}

func TestTorrentContentFilesMatchCriteria(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: noopConnPool{},
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)

	t.Run("builds EXISTS subquery and single-file name fallback with escaped ILIKE clauses", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentContentFilesMatchCriteria([]string{"subtitle", "en_us"}))
		assert.Contains(t, sqlStr, "EXISTS (SELECT 1 FROM torrent_files")
		assert.Contains(t, sqlStr, "torrent_files.info_hash = torrent_contents.info_hash")
		assert.Contains(t, sqlStr, `torrent_files.path ILIKE '%subtitle%' ESCAPE '\'`)
		assert.Contains(t, sqlStr, `torrent_files.path ILIKE '%en\_us%' ESCAPE '\'`)
		assert.Contains(t, sqlStr, `torrents.files_status = 'single'`)
		assert.Contains(t, sqlStr, `torrents.name ILIKE '%subtitle%' ESCAPE '\'`)
	})

	t.Run("empty terms omits WHERE", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentContentFilesMatchCriteria(nil))
		assert.NotContains(t, sqlStr, "EXISTS")
	})
}

func TestBuildMatchedFilesSQL(t *testing.T) {
	t.Parallel()

	hashes := [][]byte{{1, 2, 3}}
	sqlStr, args := buildMatchedFilesSQL(hashes, []string{"sub", "srt"}, 5)

	assert.Contains(t, sqlStr, "ROW_NUMBER() OVER (PARTITION BY info_hash ORDER BY")
	assert.Contains(t, sqlStr, "COUNT(*) OVER (PARTITION BY info_hash) AS total_matched")
	assert.Contains(t, sqlStr, "WHERE info_hash IN ? AND")
	assert.Contains(t, sqlStr, "WHERE rn <= ?")
	assert.Len(t, args, 6)
	assert.Equal(t, "%sub%", args[0])
	assert.Equal(t, "%srt%", args[1])
	assert.Equal(t, hashes, args[2])
	assert.Equal(t, "%sub%", args[3])
	assert.Equal(t, "%srt%", args[4])
	assert.Equal(t, uint(5), args[5])
}
