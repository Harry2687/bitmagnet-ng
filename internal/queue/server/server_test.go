package server

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/database/dao"
	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/bitmagnet-io/bitmagnet/internal/queue/handler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var errNoopConnPool = errors.New("noop conn pool")

type noopConnPool struct{}

func (noopConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errNoopConnPool
}

func (noopConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errNoopConnPool
}

func (noopConnPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errNoopConnPool
}

func (noopConnPool) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestServerHandler_LeaseDuration(t *testing.T) {
	t.Parallel()

	short := serverHandler{
		Handler: handler.Handler{JobTimeout: 30 * time.Second},
	}
	assert.Equal(t, minLeaseDuration, short.leaseDuration())

	long := serverHandler{
		Handler: handler.Handler{JobTimeout: 5 * time.Minute},
	}
	assert.Equal(t, 5*time.Minute+leaseGracePeriod, long.leaseDuration())
}

func TestServerHandler_ClaimJobQuerySQL(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: noopConnPool{},
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)

	q := dao.Use(db)
	h := serverHandler{
		Handler: handler.Handler{Queue: "process_torrent"},
		query:   q,
	}

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	sqlStr := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return h.claimJobQuery(t.Context(), dao.Use(tx), now).UnderlyingDB().Take(&model.QueueJob{})
	})

	expectedOrder := `ORDER BY "queue_jobs"."status" = 'retry',` +
		`"queue_jobs"."priority","queue_jobs"."run_after","queue_jobs"."id"`

	assert.Contains(t, sqlStr, expectedOrder)
	assert.Contains(t, sqlStr, `LIMIT 1 FOR UPDATE SKIP LOCKED`)
	assert.NotContains(t, sqlStr, `"queue_jobs"."id","queue_jobs"."id"`)
}
