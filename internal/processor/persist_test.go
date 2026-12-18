package processor

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type recordedExec struct {
	sql  string
	args []any
}

type recordingExecPool struct {
	mu    sync.Mutex
	execs []recordedExec
}

type emptySQLResult struct{}

func (emptySQLResult) LastInsertId() (int64, error) { return 0, nil }
func (emptySQLResult) RowsAffected() (int64, error) { return 1, nil }

var errUnexpectedExecPoolQuery = errors.New("unexpected query on exec pool")

func (*recordingExecPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errUnexpectedExecPoolQuery
}

func (p *recordingExecPool) ExecContext(_ context.Context, sqlStr string, args ...any) (sql.Result, error) {
	p.mu.Lock()
	p.execs = append(p.execs, recordedExec{sql: sqlStr, args: args})
	p.mu.Unlock()

	return emptySQLResult{}, nil
}

func (*recordingExecPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errUnexpectedExecPoolQuery
}

func (*recordingExecPool) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestDeleteStaleTorrentTags(t *testing.T) {
	t.Parallel()

	pool := &recordingExecPool{}
	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: pool,
	}), &gorm.Config{})
	require.NoError(t, err)

	hash := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	surviving := map[protocol.ID]struct{}{hash: {}}
	addTags := map[protocol.ID]map[string]struct{}{
		hash: {
			"armiger-viability-alive-viable": {},
			"re-added-tag":                   {},
		},
	}
	removePrefixes := map[protocol.ID]map[string]struct{}{
		hash: {
			"armiger-%_": {},
		},
	}
	removeTags := map[protocol.ID]map[string]struct{}{
		hash: {
			"stale-tag":    {},
			"re-added-tag": {},
		},
	}

	err = deleteStaleTorrentTags(t.Context(), dao.Use(db), surviving, addTags, removePrefixes, removeTags)
	require.NoError(t, err)

	pool.mu.Lock()
	execs := append([]recordedExec(nil), pool.execs...)
	pool.mu.Unlock()

	require.Len(t, execs, 2)

	prefixDelete := execs[0]
	assert.Contains(t, prefixDelete.sql, `DELETE FROM "torrent_tags"`)
	assert.Contains(t, prefixDelete.sql, `name LIKE $`)
	assert.Contains(t, prefixDelete.sql, `ESCAPE '\'`)
	assert.Contains(t, prefixDelete.sql, `"torrent_tags"."name" NOT IN`)
	assert.Contains(t, prefixDelete.args, `armiger-\%\_%`)
	assert.Contains(t, prefixDelete.args, "armiger-viability-alive-viable")
	assert.Contains(t, prefixDelete.args, "re-added-tag")

	explicitDelete := execs[1]
	assert.Contains(t, explicitDelete.sql, `DELETE FROM "torrent_tags"`)
	assert.Contains(t, explicitDelete.args, "stale-tag")
	assert.NotContains(t, explicitDelete.args, "re-added-tag")
}
