package search

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var errNoopConn = errors.New("noop conn pool")

type noopConnPool struct{}

func (noopConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errNoopConn
}

func (noopConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errNoopConn
}

func (noopConnPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errNoopConn
}

func (noopConnPool) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

type stubDBContext struct {
	q *dao.Query
}

func (s stubDBContext) Query() *dao.Query {
	return s.q
}

func (stubDBContext) TableName() string {
	return model.TableNameTorrentContent
}

func (stubDBContext) NewSubQuery(context.Context) query.SubQuery {
	return nil
}

func uintPtr(v uint) *uint {
	return &v
}

func renderCriteriaSQL(t *testing.T, db *gorm.DB, c query.Criteria) string {
	t.Helper()

	raw, err := c.Raw(stubDBContext{q: dao.Use(db)})
	require.NoError(t, err)

	return db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		var rows []model.TorrentContent

		return tx.Model(&model.TorrentContent{}).Where(raw.Query, raw.Args...).Find(&rows)
	})
}

func TestTorrentContentRangeCriteria(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: noopConnPool{},
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)

	t.Run("size range builds gte and lte conditions", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentContentSizeRangeCriteria(uintPtr(1024), uintPtr(2048)))
		assert.Contains(t, sqlStr, `"torrent_contents"."size" >= 1024`)
		assert.Contains(t, sqlStr, `"torrent_contents"."size" <= 2048`)
	})

	t.Run("size range with only min omits upper bound", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentContentSizeRangeCriteria(uintPtr(500), nil))
		assert.Contains(t, sqlStr, `"torrent_contents"."size" >= 500`)
		assert.NotContains(t, sqlStr, `"torrent_contents"."size" <=`)
	})

	t.Run("size range with nil bounds omits WHERE", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentContentSizeRangeCriteria(nil, nil))
		assert.NotContains(t, sqlStr, "WHERE")
	})

	t.Run("seeders range builds gte and lte conditions", func(t *testing.T) {
		t.Parallel()

		sqlStr := renderCriteriaSQL(t, db, TorrentContentSeedersRangeCriteria(uintPtr(5), uintPtr(100)))
		assert.Contains(t, sqlStr, `"torrent_contents"."seeders" >= 5`)
		assert.Contains(t, sqlStr, `"torrent_contents"."seeders" <= 100`)
	})

	t.Run("published_at range builds gte and lte conditions", func(t *testing.T) {
		t.Parallel()

		from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

		sqlStr := renderCriteriaSQL(t, db, TorrentContentPublishedAtRangeCriteria(&from, &to))
		assert.Contains(t, sqlStr, `"torrent_contents"."published_at" >= '2026-01-01 00:00:00'`)
		assert.Contains(t, sqlStr, `"torrent_contents"."published_at" <= '2026-02-01 00:00:00'`)
	})
}
