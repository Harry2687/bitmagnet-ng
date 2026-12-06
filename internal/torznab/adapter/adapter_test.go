package adapter

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/database/dao"
	"github.com/bitmagnet-io/bitmagnet/internal/database/query"
	"github.com/bitmagnet-io/bitmagnet/internal/database/search"
	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol"
	"github.com/bitmagnet-io/bitmagnet/internal/torznab"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var errRecordedQuery = errors.New("recorded query")

type recordedQuery struct {
	sql  string
	args []any
}

type recordingConnPool struct {
	mu      sync.Mutex
	queries []recordedQuery
}

func (*recordingConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errRecordedQuery
}

func (*recordingConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errRecordedQuery
}

func (r *recordingConnPool) QueryContext(_ context.Context, sqlStr string, args ...any) (*sql.Rows, error) {
	r.mu.Lock()
	r.queries = append(r.queries, recordedQuery{sql: sqlStr, args: args})
	r.mu.Unlock()

	return nil, errRecordedQuery
}

func (r *recordingConnPool) QueryRowContext(_ context.Context, sqlStr string, args ...any) *sql.Row {
	r.mu.Lock()
	r.queries = append(r.queries, recordedQuery{sql: sqlStr, args: args})
	r.mu.Unlock()

	return nil
}

func TestTorrentContentResultItemIMDBPrefix(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		imdbID   string
		expected string
	}{
		{name: "strips tt prefix", imdbID: "tt1234567", expected: "1234567"},
		{name: "keeps numeric without tt", imdbID: "1234567", expected: "1234567"},
		{name: "handles single char without panic", imdbID: "1", expected: "1"},
		{name: "handles empty string without panic", imdbID: "", expected: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			item := search.TorrentContentResultItem{
				TorrentContent: model.TorrentContent{
					InfoHash:    protocol.ID{1},
					PublishedAt: time.Unix(1_700_000_000, 0).UTC(),
					Torrent: model.Torrent{
						InfoHash: protocol.ID{1},
						Name:     "Example.Release",
						Size:     1024,
					},
					Content: model.Content{
						Source: "imdb",
						ID:     tc.imdbID,
					},
				},
			}

			got := torrentContentResultItemToTorznabResultItem(item)

			var found string

			for _, attr := range got.TorznabAttrs {
				if attr.AttrName == torznab.AttrImdb {
					found = attr.AttrValue
					break
				}
			}

			assert.Equal(t, tc.expected, found)
		})
	}
}

func TestSearchRequestToQueryOptionsCategoryBooksOR(t *testing.T) {
	t.Parallel()

	pool := &recordingConnPool{}
	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: pool,
	}), &gorm.Config{})
	require.NoError(t, err)

	opts, err := searchRequestToQueryOptions(torznab.SearchRequest{
		Profile: torznab.ProfileDefault,
		Type:    torznab.FunctionSearch,
		Cats:    []int{torznab.CategoryMovies.ID, torznab.CategoryBooks.ID},
	})
	require.NoError(t, err)

	_, _ = query.GenericQuery[search.TorrentContentResultItem](
		context.Background(),
		dao.Use(db),
		query.Options(append([]query.Option{query.SelectAll(), query.WithTotalCount(false)}, opts...)...),
		model.TableNameTorrentContent,
		func(ctx context.Context, q *dao.Query) query.SubQuery {
			return query.GenericSubQuery[dao.ITorrentContentDo]{
				SubQuery: q.TorrentContent.WithContext(ctx).ReadDB(),
			}
		},
	)

	pool.mu.Lock()
	queries := append([]recordedQuery(nil), pool.queries...)
	pool.mu.Unlock()

	require.NotEmpty(t, queries)

	var selectSQL string
	for _, q := range queries {
		selectSQL += q.sql + "\n"
	}

	// Movies and Books must be combined via OR, not two top-level AND clauses.
	assert.Contains(t, selectSQL, " OR ")
}
