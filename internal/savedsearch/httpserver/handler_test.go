package httpserver_test

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubService struct {
	executeFn func(
		ctx context.Context,
		slug string,
		limitOverride *uint,
	) (savedsearch.SavedSearch, search.TorrentContentResult, error)
}

func (*stubService) List(context.Context) ([]savedsearch.SavedSearch, error) {
	return nil, nil
}

func (*stubService) GetByID(context.Context, string) (savedsearch.SavedSearch, error) {
	return savedsearch.SavedSearch{}, savedsearch.ErrNotFound
}

func (*stubService) GetBySlug(context.Context, string) (savedsearch.SavedSearch, error) {
	return savedsearch.SavedSearch{}, savedsearch.ErrNotFound
}

func (*stubService) Create(context.Context, savedsearch.CreateInput) (savedsearch.SavedSearch, error) {
	return savedsearch.SavedSearch{}, nil
}

func (*stubService) Update(context.Context, savedsearch.UpdateInput) (savedsearch.SavedSearch, error) {
	return savedsearch.SavedSearch{}, nil
}

func (*stubService) Delete(context.Context, string) error {
	return nil
}

func (s *stubService) ExecuteFeed(
	ctx context.Context,
	slug string,
	limitOverride *uint,
) (savedsearch.SavedSearch, search.TorrentContentResult, error) {
	return s.executeFn(ctx, slug, limitOverride)
}

func TestFeedsHandler(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	t.Run("renders RSS + Torznab XML for enabled feed and strips .xml suffix", func(t *testing.T) {
		t.Parallel()

		var (
			gotSlug  string
			gotLimit *uint
		)

		hash := protocol.ID{0xde, 0xad, 0xbe, 0xef}
		pub := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

		item := search.TorrentContentResultItem{
			TorrentContent: model.TorrentContent{
				InfoHash:    hash,
				ContentType: model.NewNullContentType(model.ContentTypeMovie),
				PublishedAt: pub,
				Torrent: model.Torrent{
					InfoHash: hash,
					Name:     "Dune.2160p.WEB-DL",
					Size:     8_000_000_000,
				},
			},
		}

		svc := &stubService{
			executeFn: func(
				_ context.Context,
				slug string,
				limitOverride *uint,
			) (savedsearch.SavedSearch, search.TorrentContentResult, error) {
				gotSlug = slug
				gotLimit = limitOverride

				saved := savedsearch.SavedSearch{
					ID:          "1",
					Name:        "4K Sci-Fi",
					Slug:        "4k-sci-fi",
					FeedEnabled: true,
					FeedLimit:   50,
				}
				res := search.TorrentContentResult{
					Items: []search.TorrentContentResultItem{item},
				}

				return saved, res, nil
			},
		}

		engine := gin.New()
		err := httpserver.New(lazy.New(func() (savedsearch.Service, error) {
			return svc, nil
		})).Apply(engine)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/feeds/4k-sci-fi.xml?limit=15",
			nil,
		)
		require.NoError(t, err)

		req.Host = "bitmagnet.local"

		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "application/rss+xml; charset=utf-8", rec.Header().Get("Content-Type"))
		assert.Equal(t, "4k-sci-fi", gotSlug)
		require.NotNil(t, gotLimit)
		assert.Equal(t, uint(15), *gotLimit)

		var parsed torznab.SearchResult

		require.NoError(t, xml.Unmarshal(rec.Body.Bytes(), &parsed))
		assert.Equal(t, "bitmagnet - 4K Sci-Fi", parsed.Channel.Title)
		require.Len(t, parsed.Channel.Items, 1)
		assert.Equal(t, "Dune.2160p.WEB-DL", parsed.Channel.Items[0].Title)
		assert.Contains(t, parsed.Channel.Items[0].Link, "magnet:?xt=urn:btih:")
	})

	t.Run("strips sensitive query params and untrusted forwarded proto from channel link", func(t *testing.T) {
		t.Parallel()

		svc := &stubService{
			executeFn: func(
				context.Context,
				string,
				*uint,
			) (savedsearch.SavedSearch, search.TorrentContentResult, error) {
				return savedsearch.SavedSearch{Name: "Feed"}, search.TorrentContentResult{}, nil
			},
		}

		engine := gin.New()
		err := httpserver.New(lazy.New(func() (savedsearch.Service, error) {
			return svc, nil
		})).Apply(engine)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			"/feeds/feed.xml?limit=15&apikey=secret1&api_key=secret2&token=secret3",
			nil,
		)
		require.NoError(t, err)

		req.Host = "bitmagnet.local"
		req.Header.Set("X-Forwarded-Proto", "javascript")

		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)

		var parsed torznab.SearchResult

		require.NoError(t, xml.Unmarshal(rec.Body.Bytes(), &parsed))
		assert.Equal(t, "http://bitmagnet.local/feeds/feed.xml?limit=15", parsed.Channel.Link)
		assert.NotContains(t, parsed.Channel.Link, "secret")
		assert.NotContains(t, parsed.Channel.Link, "apikey")
		assert.NotContains(t, parsed.Channel.Link, "token")
	})

	t.Run("returns 404 when feed is not found or disabled", func(t *testing.T) {
		t.Parallel()

		svc := &stubService{
			executeFn: func(
				context.Context,
				string,
				*uint,
			) (savedsearch.SavedSearch, search.TorrentContentResult, error) {
				return savedsearch.SavedSearch{}, search.TorrentContentResult{}, savedsearch.ErrNotFound
			},
		}

		engine := gin.New()
		err := httpserver.New(lazy.New(func() (savedsearch.Service, error) {
			return svc, nil
		})).Apply(engine)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/feeds/missing", nil)
		require.NoError(t, err)

		engine.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("returns 400 for invalid limit query param", func(t *testing.T) {
		t.Parallel()

		svc := &stubService{}

		engine := gin.New()
		err := httpserver.New(lazy.New(func() (savedsearch.Service, error) {
			return svc, nil
		})).Apply(engine)
		require.NoError(t, err)

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/feeds/valid?limit=0", nil)
		require.NoError(t, err)

		engine.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}
