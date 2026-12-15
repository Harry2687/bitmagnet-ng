package queue

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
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

func TestContentTypeFilterScopeSQL(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: noopConnPool{}}), &gorm.Config{DryRun: true})
	require.NoError(t, err)

	d := dao.Use(db)

	t.Run("groups OR content_type IS NULL inside EXISTS correlation", func(t *testing.T) {
		t.Parallel()

		scope := contentTypeFilterScope(d, []model.NullContentType{
			model.NewNullContentType(model.ContentTypeMovie),
			model.NewNullContentType(model.ContentTypeTvShow),
			{},
		})

		sqlStr := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			q := dao.Use(tx)
			return q.Torrent.Scopes(scope).UnderlyingDB().Find(&[]model.Torrent{})
		})

		assert.Contains(
			t,
			sqlStr,
			`EXISTS (SELECT * FROM "torrent_contents" WHERE `+
				`"torrent_contents"."info_hash" = "torrents"."info_hash" `+
				`AND ("torrent_contents"."content_type" IN ('movie','tv_show') `+
				`OR "torrent_contents"."content_type" IS NULL))`,
		)
	})

	t.Run("unknown only uses IS NULL without empty IN", func(t *testing.T) {
		t.Parallel()

		scope := contentTypeFilterScope(d, []model.NullContentType{{}})

		sqlStr := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			q := dao.Use(tx)
			return q.Torrent.Scopes(scope).UnderlyingDB().Find(&[]model.Torrent{})
		})

		assert.Contains(
			t,
			sqlStr,
			`EXISTS (SELECT * FROM "torrent_contents" WHERE `+
				`"torrent_contents"."info_hash" = "torrents"."info_hash" `+
				`AND "torrent_contents"."content_type" IS NULL)`,
		)
		assert.NotContains(t, sqlStr, `IN ()`)
	})
}
