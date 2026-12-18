package adapter

import (
	"context"
	"errors"
	"strings"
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

type fakeFallbackSearch struct {
	search.Search
	torrentContentFn func(ctx context.Context, options ...query.Option) (search.TorrentContentResult, error)
	contentFn        func(ctx context.Context, options ...query.Option) (search.ContentResult, error)
}

func (f *fakeFallbackSearch) TorrentContent(
	ctx context.Context,
	options ...query.Option,
) (search.TorrentContentResult, error) {
	return f.torrentContentFn(ctx, options...)
}

func (f *fakeFallbackSearch) Content(
	ctx context.Context,
	options ...query.Option,
) (search.ContentResult, error) {
	return f.contentFn(ctx, options...)
}

func makeTestTorrentContentItem(
	hashHex string,
	name string,
	ct model.NullContentType,
	content *model.Content,
	episodes model.Episodes,
) search.TorrentContentResultItem {
	hash := protocol.MustParseID(hashHex)
	tc := model.TorrentContent{
		InfoHash:    hash,
		ContentType: ct,
		Episodes:    episodes,
		PublishedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		Torrent: model.Torrent{
			InfoHash: hash,
			Name:     name,
			Size:     2_000_000_000,
		},
	}

	if content != nil {
		tc.ContentSource = model.NewNullString(content.Source)
		tc.ContentID = model.NewNullString(content.ID)
		tc.Content = *content
	}

	return search.TorrentContentResultItem{TorrentContent: tc}
}

func TestRescueUnlinkedIDResults(t *testing.T) {
	t.Parallel()

	hashA := "0123456789abcdef0123456789abcdef01234567"
	hashB := "abcdef0123456789abcdef0123456789abcdef01"
	hashC := "1111111111111111111111111111111111111111"
	hashD := "2222222222222222222222222222222222222222"
	hashE := "3333333333333333333333333333333333333333"
	hashF := "4444444444444444444444444444444444444444"

	t.Run("disabled FallbackTitleSearch skips fallback", func(t *testing.T) {
		t.Parallel()

		calls := 0
		fs := &fakeFallbackSearch{
			torrentContentFn: func(context.Context, ...query.Option) (search.TorrentContentResult, error) {
				calls++
				return search.TorrentContentResult{}, nil
			},
			contentFn: func(context.Context, ...query.Option) (search.ContentResult, error) {
				t.Fatal("Content should not be called when disabled")
				return search.ContentResult{}, nil
			},
		}

		res, err := New(fs).Search(t.Context(), torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionMovie,
			TMDBID:  model.NewNullString("438631"),
		})
		require.NoError(t, err)
		assert.Equal(t, 1, calls)
		assert.Empty(t, res.Channel.Items)
	})

	t.Run("skips fallback when primary results already reach limit", func(t *testing.T) {
		t.Parallel()

		calls := 0
		profile := torznab.ProfileDefault
		profile.FallbackTitleSearch = true
		profile.DefaultLimit = 1
		profile.MaxLimit = 1

		fs := &fakeFallbackSearch{
			torrentContentFn: func(context.Context, ...query.Option) (search.TorrentContentResult, error) {
				calls++

				return search.TorrentContentResult{
					Items: []search.TorrentContentResultItem{
						makeTestTorrentContentItem(
							hashA,
							"Dune.2021.1080p.mkv",
							model.NewNullContentType(model.ContentTypeMovie),
							&model.Content{
								Type:   model.ContentTypeMovie,
								Source: "tmdb",
								ID:     "438631",
								Title:  "Dune",
							},
							nil,
						),
					},
				}, nil
			},
		}

		res, err := New(fs).Search(t.Context(), torznab.SearchRequest{
			Profile: profile,
			Type:    torznab.FunctionMovie,
			TMDBID:  model.NewNullString("438631"),
		})
		require.NoError(t, err)
		assert.Equal(t, 1, calls)
		assert.Len(t, res.Channel.Items, 1)
	})

	t.Run("rescues unlinked movie using hydrated content without extra Content query", func(t *testing.T) {
		t.Parallel()

		profile := torznab.ProfileDefault
		profile.FallbackTitleSearch = true

		content := &model.Content{
			Type:          model.ContentTypeMovie,
			Source:        "tmdb",
			ID:            "438631",
			Title:         "Dune",
			OriginalTitle: model.NewNullString("Dune Part One"),
			ReleaseYear:   2021,
		}

		tcCalls := 0
		fs := &fakeFallbackSearch{
			torrentContentFn: func(context.Context, ...query.Option) (search.TorrentContentResult, error) {
				tcCalls++
				if tcCalls == 1 {
					return search.TorrentContentResult{
						Items: []search.TorrentContentResultItem{
							makeTestTorrentContentItem(
								hashA,
								"Dune.2021.2160p.WEB-DL.mkv",
								model.NewNullContentType(model.ContentTypeMovie),
								content,
								nil,
							),
						},
					}, nil
				}

				return search.TorrentContentResult{
					Items: []search.TorrentContentResultItem{
						// Duplicate infohash from primary: skipped.
						makeTestTorrentContentItem(
							hashA,
							"Dune.2021.2160p.WEB-DL.mkv",
							model.NewNullContentType(model.ContentTypeMovie),
							nil,
							nil,
						),
						// Unknown content type unlinked match with subgroup prefix -> Movie
						// (2000).
						makeTestTorrentContentItem(
							hashB,
							"[ReleaseGroup] Dune Part One (2021) 1080p.mkv",
							model.NullContentType{},
							nil,
							nil,
						),
						// Wrong release year (remake): rejected.
						makeTestTorrentContentItem(
							hashC,
							"Dune.1984.1080p.BluRay.mkv",
							model.NewNullContentType(model.ContentTypeMovie),
							nil,
							nil,
						),
						// Unrelated title: rejected.
						makeTestTorrentContentItem(
							hashD,
							"Arrival.of.Dune.Document.2021.mkv",
							model.NewNullContentType(model.ContentTypeMovie),
							nil,
							nil,
						),
						// Wrong content type: rejected.
						makeTestTorrentContentItem(
							hashE,
							"Dune.2021.OST.FLAC",
							model.NewNullContentType(model.ContentTypeMusic),
							nil,
							nil,
						),
					},
				}, nil
			},
			contentFn: func(context.Context, ...query.Option) (search.ContentResult, error) {
				t.Fatal("Content should not be called when primary item already has hydrated content")
				return search.ContentResult{}, nil
			},
		}

		res, err := New(fs).Search(t.Context(), torznab.SearchRequest{
			Profile: profile,
			Type:    torznab.FunctionMovie,
			TMDBID:  model.NewNullString("438631"),
		})
		require.NoError(t, err)
		assert.Equal(t, 2, tcCalls)
		require.Len(t, res.Channel.Items, 2)
		assert.Equal(t, "Dune.2021.2160p.WEB-DL.mkv", res.Channel.Items[0].Title)
		assert.Equal(t, "[ReleaseGroup] Dune Part One (2021) 1080p.mkv", res.Channel.Items[1].Title)
		assert.Equal(t, model.ContentTypeMovie.Label(), res.Channel.Items[1].Category)
		assert.Contains(t, res.Channel.Items[1].TorznabAttrs, torznab.SearchResultItemTorznabAttr{
			AttrName:  torznab.AttrCategory,
			AttrValue: "2000",
		})
	})

	t.Run(
		"resolves TV title via Content on empty primary ID search and filters season/episode",
		func(t *testing.T) {
			t.Parallel()

			profile := torznab.ProfileDefault
			profile.FallbackTitleSearch = true

			contentCalls := 0
			tcCalls := 0

			fs := &fakeFallbackSearch{
				torrentContentFn: func(context.Context, ...query.Option) (search.TorrentContentResult, error) {
					tcCalls++
					if tcCalls == 1 {
						return search.TorrentContentResult{}, nil
					}

					return search.TorrentContentResult{
						Items: []search.TorrentContentResultItem{
							// Matches S02E05 by name.
							makeTestTorrentContentItem(
								hashA,
								"Severance.S02E05.1080p.WEB-DL.mkv",
								model.NullContentType{},
								nil,
								nil,
							),
							// Season 2 pack by structured Episodes: admitted.
							makeTestTorrentContentItem(
								hashB,
								"Severance.Season.2.Complete.1080p",
								model.NewNullContentType(model.ContentTypeTvShow),
								nil,
								model.Episodes{2: {}},
							),
							// Wrong season: rejected.
							makeTestTorrentContentItem(
								hashC,
								"Severance.S01E05.1080p.mkv",
								model.NullContentType{},
								nil,
								nil,
							),
							// Wrong episode: rejected.
							makeTestTorrentContentItem(
								hashD,
								"Severance.S02E06.1080p.mkv",
								model.NullContentType{},
								nil,
								nil,
							),
							// Unrelated extra with no episode info: rejected.
							makeTestTorrentContentItem(
								hashE,
								"Severance.Behind.The.Scenes.1080p.mkv",
								model.NullContentType{},
								nil,
								nil,
							),
							// Different episode in structured Episodes: rejected.
							makeTestTorrentContentItem(
								hashF,
								"Severance.S02E07.1080p.mkv",
								model.NewNullContentType(model.ContentTypeTvShow),
								nil,
								model.Episodes{2: {7: {}}},
							),
						},
					}, nil
				},
				contentFn: func(context.Context, ...query.Option) (search.ContentResult, error) {
					contentCalls++

					return search.ContentResult{
						Items: []search.ContentResultItem{
							{
								Content: model.Content{
									Type:   model.ContentTypeTvShow,
									Source: model.SourceTmdb,
									ID:     "95396",
									Title:  "Severance",
								},
							},
						},
					}, nil
				},
			}

			res, err := New(fs).Search(t.Context(), torznab.SearchRequest{
				Profile: profile,
				Type:    torznab.FunctionTV,
				IMDBID:  model.NewNullString("11280740"),
				Season:  model.NewNullInt(2),
				Episode: model.NewNullInt(5),
			})
			require.NoError(t, err)
			assert.Equal(t, 1, contentCalls)
			assert.Equal(t, 2, tcCalls)
			require.Len(t, res.Channel.Items, 2)
			assert.Equal(t, "Severance.S02E05.1080p.WEB-DL.mkv", res.Channel.Items[0].Title)
			assert.Equal(t, model.ContentTypeTvShow.Label(), res.Channel.Items[0].Category)
			assert.Contains(t, res.Channel.Items[0].TorznabAttrs, torznab.SearchResultItemTorznabAttr{
				AttrName:  torznab.AttrCategory,
				AttrValue: "5000",
			})
			assert.Equal(t, "Severance.Season.2.Complete.1080p", res.Channel.Items[1].Title)
		},
	)

	t.Run("degrades gracefully if fallback query returns an error", func(t *testing.T) {
		t.Parallel()

		profile := torznab.ProfileDefault
		profile.FallbackTitleSearch = true

		content := &model.Content{
			Type:   model.ContentTypeMovie,
			Source: "tmdb",
			ID:     "438631",
			Title:  "Dune",
		}

		tcCalls := 0
		fs := &fakeFallbackSearch{
			torrentContentFn: func(context.Context, ...query.Option) (search.TorrentContentResult, error) {
				tcCalls++
				if tcCalls == 1 {
					return search.TorrentContentResult{
						Items: []search.TorrentContentResultItem{
							makeTestTorrentContentItem(
								hashA,
								"Dune.2021.1080p.mkv",
								model.NewNullContentType(model.ContentTypeMovie),
								content,
								nil,
							),
						},
					}, nil
				}

				return search.TorrentContentResult{}, errors.New("simulated timeout")
			},
		}

		res, err := New(fs).Search(t.Context(), torznab.SearchRequest{
			Profile: profile,
			Type:    torznab.FunctionMovie,
			TMDBID:  model.NewNullString("438631"),
		})
		require.NoError(t, err)
		assert.Len(t, res.Channel.Items, 1)
	})
}

func TestBuildFallbackQueryOptionsSQL(t *testing.T) {
	t.Parallel()

	pool := &recordingConnPool{}
	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: pool,
	}), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Use(exclause.New()))

	minSeeders := uint(3)
	profile := torznab.Profile{
		ID:                  "native",
		RequiredTags:        []string{"armiger-viability-alive-viable"},
		ExcludedTags:        []string{"armiger-mondrian-failed"},
		MinSeeders:          &minSeeders,
		FallbackTitleSearch: true,
	}.MergeDefaults()

	opts := buildFallbackQueryOptions(
		torznab.SearchRequest{
			Profile: profile,
			Type:    torznab.FunctionMovie,
			TMDBID:  model.NewNullString("438631"),
		},
		fallbackTarget{
			titles:      []string{"Dune"},
			year:        2021,
			contentType: model.ContentTypeMovie,
		},
		20,
	)

	_, _ = query.GenericQuery[search.TorrentContentResultItem](
		context.Background(),
		dao.Use(db),
		query.Options(opts...),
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

	var selectSQL string

	for _, q := range queries {
		if strings.Contains(q.sql, `FROM "torrent_contents"`) {
			selectSQL = q.sql
			break
		}
	}

	require.NotEmpty(t, selectSQL)
	assert.Contains(t, selectSQL, `"torrent_contents"."content_id" IS NULL`)
	assert.Contains(t, selectSQL, `"torrent_contents"."content_type" IS NULL`)
	assert.Contains(t, selectSQL, "torrent_contents.tsv @@")
	assert.Contains(t, selectSQL, "EXISTS (SELECT")
	assert.Contains(t, selectSQL, "NOT EXISTS (SELECT")
	assert.Contains(t, selectSQL, `"torrent_contents"."seeders" >= $`)
}
