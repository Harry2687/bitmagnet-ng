package adapter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/exclause"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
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

			got := torrentContentResultItemToTorznabResultItem(item, "", false)

			var found string

			for _, attr := range got.TorznabAttrs {
				if attr.AttrName == torznab.AttrImdb {
					found = attr.AttrValue
					break
				}
			}

			assert.Equal(t, tc.expected, found)
			assert.Equal(t, item.Torrent.MagnetURI(), got.Link)
			require.NotNil(t, got.GUID)
			assert.False(t, got.GUID.IsPermaLink)
			assert.Equal(t, item.InfoHash.String(), got.GUID.Value)
			assert.Empty(t, got.Comments)
		})
	}
}

func TestTorrentContentResultItemPermalinksSubcategoriesAndTVDB(t *testing.T) {
	t.Parallel()

	hash := protocol.MustParseID("abcdef0123456789abcdef0123456789abcdef01")
	item := search.TorrentContentResultItem{
		TorrentContent: model.TorrentContent{
			InfoHash:        hash,
			ContentType:     model.NewNullContentType(model.ContentTypeMovie),
			VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV2160p),
			Video3D:         model.NewNullVideo3D(model.Video3DV3DSBS),
			PublishedAt:     time.Unix(1_700_000_000, 0).UTC(),
			Torrent: model.Torrent{
				InfoHash: hash,
				Name:     "Avatar.2009.2160p.3D.SBS.mkv",
				Size:     12_000_000_000,
			},
			Content: model.Content{
				Type:   model.ContentTypeMovie,
				Source: model.SourceTmdb,
				ID:     "19995",
				Attributes: []model.ContentAttribute{
					{Source: model.SourceTvdb, Key: "id", Value: "99999"},
				},
			},
		},
	}

	got := torrentContentResultItemToTorznabResultItem(item, "https://bitmagnet.example.com/bm", false)

	expectedPermalink := "https://bitmagnet.example.com/bm/webui/torrents/permalink/" + hash.String()

	assert.Equal(t, item.Torrent.MagnetURI(), got.Link)
	assert.Equal(t, expectedPermalink, got.Comments)
	require.NotNil(t, got.GUID)
	assert.True(t, got.GUID.IsPermaLink)
	assert.Equal(t, expectedPermalink, got.GUID.Value)

	var cats []string

	var tvdbID string

	for _, attr := range got.TorznabAttrs {
		if attr.AttrName == torznab.AttrCategory {
			cats = append(cats, attr.AttrValue)
		}

		if attr.AttrName == torznab.AttrTvdb {
			tvdbID = attr.AttrValue
		}
	}

	assert.Equal(t, []string{"2000", "2040", "2045", "2060"}, cats)
	assert.Equal(t, "99999", tvdbID)
}

func TestTorrentContentResultItemIncludeTags(t *testing.T) {
	t.Parallel()

	hash := protocol.MustParseID("abcdef0123456789abcdef0123456789abcdef01")
	item := search.TorrentContentResultItem{
		TorrentContent: model.TorrentContent{
			InfoHash:    hash,
			ContentType: model.NewNullContentType(model.ContentTypeMovie),
			PublishedAt: time.Unix(1_700_000_000, 0).UTC(),
			Torrent: model.Torrent{
				InfoHash: hash,
				Name:     "Example.2026.1080p.mkv",
				Size:     1_000_000_000,
				Tags: []model.TorrentTag{
					{InfoHash: hash, Name: "armiger-viability-alive-viable"},
					{InfoHash: hash, Name: "armiger-lang-english"},
					{InfoHash: hash, Name: "armiger-lang-english"},
				},
			},
		},
	}

	withTags := torrentContentResultItemToTorznabResultItem(item, "", true)

	var emittedTags []string

	for _, attr := range withTags.TorznabAttrs {
		if attr.AttrName == torznab.AttrTag {
			emittedTags = append(emittedTags, attr.AttrValue)
		}
	}

	assert.Equal(t, []string{"armiger-lang-english", "armiger-viability-alive-viable"}, emittedTags)

	withoutTags := torrentContentResultItemToTorznabResultItem(item, "", false)

	for _, attr := range withoutTags.TorznabAttrs {
		assert.NotEqual(t, torznab.AttrTag, attr.AttrName)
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

func captureTorznabSearchSQL(t *testing.T, req torznab.SearchRequest) (string, []any) {
	t.Helper()

	pool := &recordingConnPool{}
	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: pool,
	}), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Use(exclause.New()))

	opts, err := searchRequestToQueryOptions(req)
	require.NoError(t, err)

	allOpts := make([]query.Option, 0, 2+len(opts))
	allOpts = append(allOpts, search.TorrentContentDefaultOption(), query.WithTotalCount(false))
	allOpts = append(allOpts, opts...)

	_, _ = query.GenericQuery[search.TorrentContentResultItem](
		context.Background(),
		dao.Use(db),
		query.Options(allOpts...),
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

	for _, q := range queries {
		if strings.Contains(q.sql, `FROM "torrent_contents"`) {
			return q.sql + " " + fmt.Sprint(q.args), q.args
		}
	}

	require.FailNowf(t, "missing torrent_contents query", "queries: %+v", queries)

	return "", nil
}

func TestSearchRequestSQLFeatures(t *testing.T) {
	t.Parallel()

	t.Run("daily episode query uses FTS date phrase instead of JSONB season", func(t *testing.T) {
		t.Parallel()

		combined, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile:     torznab.ProfileDefault,
			Type:        torznab.FunctionTV,
			Query:       "The Daily Show",
			EpisodeDate: model.Date{Year: 2024, Month: 1, Day: 15},
		})

		assert.Contains(t, combined, "torrent_contents.tsv @@")
		assert.NotContains(t, combined, "episodes")
		assert.Contains(t, combined, "the & daily & show & 2024 <-> 01 <-> 15")
	})

	t.Run("season search uses GIN @> operator and PacksFirst ordering", func(t *testing.T) {
		t.Parallel()

		sqlStr, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionTV,
			Season:  model.NewNullInt(1),
		})

		assert.Contains(t, sqlStr, `torrent_contents.episodes @> '{"1":{}}'::jsonb`)
		assert.NotContains(t, sqlStr, "#>")
		assert.Contains(
			t,
			sqlStr,
			"COALESCE((torrent_contents.episodes -> '1' = '{}'::jsonb), false) AS _order_0",
		)
	})

	t.Run("episode search matches both exact episode and season packs with GIN @>", func(t *testing.T) {
		t.Parallel()

		sqlStr, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionTV,
			Season:  model.NewNullInt(2),
			Episode: model.NewNullInt(5),
		})

		assert.Contains(t, sqlStr, `torrent_contents.episodes @> '{"2":{}}'::jsonb`)
		assert.Contains(t, sqlStr, `torrent_contents.episodes->'2' = '{}'::jsonb`)
		assert.Contains(t, sqlStr, `torrent_contents.episodes @> '{"2":{"5":{}}}'::jsonb`)
		assert.NotContains(t, sqlStr, "#>")
		assert.NotContains(t, sqlStr, `= '{}'::jsonb), false) AS _order_0`)
	})

	t.Run("PacksFirst combines cleanly with relevance query", func(t *testing.T) {
		t.Parallel()

		sqlStr, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionTV,
			Query:   "Severance",
			Season:  model.NewNullInt(1),
		})

		assert.Contains(
			t,
			sqlStr,
			"COALESCE((torrent_contents.episodes -> '1' = '{}'::jsonb), false) AS _order_0",
		)
		assert.Contains(t, sqlStr, "ts_rank_cd(torrent_contents.tsv")
		assert.Contains(t, sqlStr, "_order_1")
	})

	t.Run("ID searches avoid LEFT JOIN content and preserve generic t=search", func(t *testing.T) {
		t.Parallel()

		imdbSQL, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionSearch,
			IMDBID:  model.NewNullString("1234567"),
		})
		assert.NotContains(t, imdbSQL, `LEFT JOIN "content"`)
		assert.Contains(t, imdbSQL, "content_attributes")
		assert.NotContains(t, imdbSQL, "AND content_type =")
		assert.Contains(t, imdbSQL, "tt1234567")

		tvdbSQL, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionTV,
			TVDBID:  model.NewNullString("81189"),
		})
		assert.NotContains(t, tvdbSQL, `LEFT JOIN "content"`)
		assert.Contains(t, tvdbSQL, "content_attributes")
		assert.Contains(t, tvdbSQL, "AND content_type =")
		assert.Contains(t, tvdbSQL, "81189")

		tmdbSQL, _ := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionMovie,
			TMDBID:  model.NewNullString("550"),
		})
		assert.NotContains(t, tmdbSQL, `LEFT JOIN "content"`)
		assert.Contains(t, tmdbSQL, `"torrent_contents"."content_source" =`)
		assert.Contains(t, tmdbSQL, "tmdb")
		assert.Contains(t, tmdbSQL, "550")
	})
}
