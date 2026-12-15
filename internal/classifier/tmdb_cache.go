package classifier

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	lru "github.com/hashicorp/golang-lru/v2/expirable"
	"golang.org/x/sync/singleflight"
)

const (
	tmdbCacheSize        = 10_000
	tmdbCachePositiveTTL = 30 * time.Minute
	tmdbCacheNotFoundTTL = 5 * time.Minute
)

type tmdbCacheEntry struct {
	val any
	err error
}

type cachedTMDBClient struct {
	inner tmdb.Client
	hit   *lru.LRU[string, tmdbCacheEntry]
	miss  *lru.LRU[string, tmdbCacheEntry]
	sf    singleflight.Group
}

func newCachedTMDBClient(inner tmdb.Client) tmdb.Client {
	return &cachedTMDBClient{
		inner: inner,
		hit:   lru.NewLRU[string, tmdbCacheEntry](tmdbCacheSize, nil, tmdbCachePositiveTTL),
		miss:  lru.NewLRU[string, tmdbCacheEntry](tmdbCacheSize, nil, tmdbCacheNotFoundTTL),
	}
}

func (c *cachedTMDBClient) ValidateAPIKey(ctx context.Context) error {
	return c.inner.ValidateAPIKey(ctx)
}

func (c *cachedTMDBClient) SearchMovie(
	ctx context.Context,
	req tmdb.SearchMovieRequest,
) (tmdb.SearchMovieResponse, error) {
	key := fmt.Sprintf(
		"sm:%s:%t:%s:%s:%s:%s",
		strings.ToLower(req.Query),
		req.IncludeAdult,
		req.Language.String,
		req.PrimaryReleaseYear.String(),
		req.Year.String(),
		req.Region.String,
	)

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.SearchMovie(ctx, req)
	})
	if err != nil {
		return tmdb.SearchMovieResponse{}, err
	}

	return val.(tmdb.SearchMovieResponse), nil
}

func (c *cachedTMDBClient) MovieDetails(
	ctx context.Context,
	req tmdb.MovieDetailsRequest,
) (tmdb.MovieDetailsResponse, error) {
	key := fmt.Sprintf("md:%d:%s:%s", req.ID, req.Language.String, strings.Join(req.AppendToResponse, ","))

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.MovieDetails(ctx, req)
	})
	if err != nil {
		return tmdb.MovieDetailsResponse{}, err
	}

	return val.(tmdb.MovieDetailsResponse), nil
}

func (c *cachedTMDBClient) MovieAlternativeTitles(
	ctx context.Context,
	req tmdb.MovieAlternativeTitlesRequest,
) (tmdb.MovieAlternativeTitlesResponse, error) {
	key := fmt.Sprintf("mat:%d:%s", req.ID, req.Country.String)

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.MovieAlternativeTitles(ctx, req)
	})
	if err != nil {
		return tmdb.MovieAlternativeTitlesResponse{}, err
	}

	return val.(tmdb.MovieAlternativeTitlesResponse), nil
}

func (c *cachedTMDBClient) SearchTv(
	ctx context.Context,
	req tmdb.SearchTvRequest,
) (tmdb.SearchTvResponse, error) {
	key := fmt.Sprintf(
		"st:%s:%s:%t:%s:%s",
		strings.ToLower(req.Query),
		req.FirstAirDateYear.String(),
		req.IncludeAdult,
		req.Language.String,
		req.Year.String(),
	)

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.SearchTv(ctx, req)
	})
	if err != nil {
		return tmdb.SearchTvResponse{}, err
	}

	return val.(tmdb.SearchTvResponse), nil
}

func (c *cachedTMDBClient) TvDetails(
	ctx context.Context,
	req tmdb.TvDetailsRequest,
) (tmdb.TvDetailsResponse, error) {
	key := fmt.Sprintf("td:%d:%s:%s", req.SeriesID, req.Language.String, strings.Join(req.AppendToResponse, ","))

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.TvDetails(ctx, req)
	})
	if err != nil {
		return tmdb.TvDetailsResponse{}, err
	}

	return val.(tmdb.TvDetailsResponse), nil
}

func (c *cachedTMDBClient) TvAlternativeTitles(
	ctx context.Context,
	req tmdb.TvAlternativeTitlesRequest,
) (tmdb.TvAlternativeTitlesResponse, error) {
	key := fmt.Sprintf("tat:%d", req.SeriesID)

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.TvAlternativeTitles(ctx, req)
	})
	if err != nil {
		return tmdb.TvAlternativeTitlesResponse{}, err
	}

	return val.(tmdb.TvAlternativeTitlesResponse), nil
}

func (c *cachedTMDBClient) FindByID(
	ctx context.Context,
	req tmdb.FindByIDRequest,
) (tmdb.FindByIDResponse, error) {
	key := fmt.Sprintf("fi:%s:%s:%s", req.ExternalSource, req.ExternalID, req.Language.String)

	val, err := c.doCached(ctx, key, func() (any, error) {
		return c.inner.FindByID(ctx, req)
	})
	if err != nil {
		return tmdb.FindByIDResponse{}, err
	}

	return val.(tmdb.FindByIDResponse), nil
}

func (c *cachedTMDBClient) doCached(
	ctx context.Context,
	key string,
	fn func() (any, error),
) (any, error) {
	if entry, ok := c.hit.Get(key); ok {
		return entry.val, nil
	}

	if entry, ok := c.miss.Get(key); ok {
		return nil, entry.err
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	res, err, _ := c.sf.Do(key, func() (any, error) {
		if entry, ok := c.hit.Get(key); ok {
			return entry.val, nil
		}

		if entry, ok := c.miss.Get(key); ok {
			return nil, entry.err
		}

		val, callErr := fn()
		if callErr == nil {
			c.hit.Add(key, tmdbCacheEntry{val: val})
			return val, nil
		}

		if errors.Is(callErr, tmdb.ErrNotFound) {
			c.miss.Add(key, tmdbCacheEntry{err: callErr})
		}

		return nil, callErr
	})

	return res, err
}
