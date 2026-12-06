package query

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const testTableTorrentContents = "torrent_contents"

var errDryRunPool = errors.New("dry run pool")

type dryRunConnPool struct{}

func (dryRunConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errDryRunPool
}

func (dryRunConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errDryRunPool
}

func (dryRunConnPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errDryRunPool
}

func (dryRunConnPool) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestTryCteStrategy(t *testing.T) {
	t.Parallel()

	b := newQueryContext(dbContext{tableName: testTableTorrentContents}).
		Limit(100).
		OrderBy(OrderByColumn{
			OrderByColumn: clause.OrderByColumn{
				Column: clause.Column{Table: testTableTorrentContents, Name: "published_at"},
				Desc:   true,
			},
		})
	assert.False(t, b.shouldTryCteStrategy())

	bWithCte := b.TryCte(true)
	assert.True(t, bWithCte.shouldTryCteStrategy())
}

func TestApplySelectContinuesAfterQueryStringRankField(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: dryRunConnPool{},
	}), &gorm.Config{DryRun: true})
	require.NoError(t, err)

	b := newQueryContext(dbContext{tableName: testTableTorrentContents}).
		QueryString("severance").
		OrderBy(
			OrderByColumn{
				OrderByColumn: clause.OrderByColumn{
					Column: clause.Column{Name: QueryStringRankField},
					Desc:   true,
				},
			},
			OrderByColumn{
				OrderByColumn: clause.OrderByColumn{
					Column: clause.Column{Table: testTableTorrentContents, Name: "published_at"},
					Desc:   true,
				},
			},
		)

	tx := db.Session(&gorm.Session{DryRun: true}).Table(testTableTorrentContents)
	require.NoError(t, b.applySelect(tx, true))
	tx.Find(&[]struct{}{})

	sqlStr := tx.Statement.SQL.String()

	assert.Contains(t, sqlStr, "ts_rank_cd(torrent_contents.tsv")
	assert.Contains(t, sqlStr, "_order_0")
	assert.Contains(t, sqlStr, `"torrent_contents"."published_at" AS _order_1`)
}
