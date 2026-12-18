package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestTorrentTagCriteria(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: noopConnPool{},
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)

	t.Run("TorrentTagCriteria builds EXISTS with IN for OR semantics", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentTagCriteria("a", "b", "a"))
		assert.Contains(t, sqlStr, "EXISTS (SELECT")
		assert.Contains(t, sqlStr, `"torrent_tags"."name" IN ('a','b')`)
		assert.Equal(t, 1, countSubstring(sqlStr, "EXISTS (SELECT"))
	})

	t.Run("TorrentRequiredTagsCriteria builds one EXISTS per tag for AND semantics", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentRequiredTagsCriteria("a", "b", "a"))
		assert.Contains(t, sqlStr, `"torrent_tags"."name" = 'a'`)
		assert.Contains(t, sqlStr, `"torrent_tags"."name" = 'b'`)
		assert.Equal(t, 2, countSubstring(sqlStr, "EXISTS (SELECT"))
	})

	t.Run("TorrentTagNotCriteria builds NOT EXISTS with IN", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentTagNotCriteria("dead", "raw", ""))
		assert.Contains(t, sqlStr, "NOT EXISTS (SELECT")
		assert.Contains(t, sqlStr, `"torrent_tags"."name" IN ('dead','raw')`)
	})

	t.Run("empty required or excluded tags omit WHERE", func(t *testing.T) {
		t.Parallel()

		reqSQL := renderCriteriaSQL(t, db, TorrentRequiredTagsCriteria("", "  "))
		notSQL := renderCriteriaSQL(t, db, TorrentTagNotCriteria(""))
		assert.NotContains(t, reqSQL, "EXISTS")
		assert.NotContains(t, notSQL, "EXISTS")
	})
}

func countSubstring(haystack, needle string) int {
	count := 0

	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			count++
		}
	}

	return count
}
