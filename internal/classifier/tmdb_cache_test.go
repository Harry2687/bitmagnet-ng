package classifier

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCachedTMDBClient_CoalescesAndCaches(t *testing.T) {
	t.Parallel()

	mockClient := tmdb_mocks.NewClient(t)

	var calls atomic.Int32

	mockClient.EXPECT().
		SearchMovie(mock.Anything, tmdb.SearchMovieRequest{Query: "Inception", IncludeAdult: true}).
		RunAndReturn(func(context.Context, tmdb.SearchMovieRequest) (tmdb.SearchMovieResponse, error) {
			calls.Add(1)

			return tmdb.SearchMovieResponse{
				Results: []tmdb.SearchMovieResult{{ID: 27205, Title: "Inception"}},
			}, nil
		})

	cached := newCachedTMDBClient(mockClient)

	const workers = 8

	results := make([]tmdb.SearchMovieResponse, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)

		go func(idx int) {
			defer wg.Done()

			results[idx], errs[idx] = cached.SearchMovie(t.Context(), tmdb.SearchMovieRequest{
				Query:        "Inception",
				IncludeAdult: true,
			})
		}(i)
	}

	wg.Wait()

	for i := range workers {
		require.NoError(t, errs[i])
		require.Len(t, results[i].Results, 1)
		assert.Equal(t, int64(27205), results[i].Results[0].ID)
	}

	assert.Equal(t, int32(1), calls.Load())
}

func TestCachedTMDBClient_AlternativeTitlesCached(t *testing.T) {
	t.Parallel()

	mockClient := tmdb_mocks.NewClient(t)

	var movieCalls, tvCalls atomic.Int32

	mockClient.EXPECT().
		MovieAlternativeTitles(mock.Anything, tmdb.MovieAlternativeTitlesRequest{ID: 123}).
		RunAndReturn(func(
			context.Context,
			tmdb.MovieAlternativeTitlesRequest,
		) (tmdb.MovieAlternativeTitlesResponse, error) {
			movieCalls.Add(1)

			return tmdb.MovieAlternativeTitlesResponse{
				ID:     123,
				Titles: []tmdb.AlternativeTitle{{Title: "Alt Movie"}},
			}, nil
		})

	mockClient.EXPECT().
		TvAlternativeTitles(mock.Anything, tmdb.TvAlternativeTitlesRequest{SeriesID: 456}).
		RunAndReturn(func(
			context.Context,
			tmdb.TvAlternativeTitlesRequest,
		) (tmdb.TvAlternativeTitlesResponse, error) {
			tvCalls.Add(1)

			return tmdb.TvAlternativeTitlesResponse{
				ID:      456,
				Results: []tmdb.AlternativeTitle{{Title: "Alt Show"}},
			}, nil
		})

	cached := newCachedTMDBClient(mockClient)

	for range 3 {
		mResp, err := cached.MovieAlternativeTitles(t.Context(), tmdb.MovieAlternativeTitlesRequest{ID: 123})
		require.NoError(t, err)
		assert.Len(t, mResp.Titles, 1)

		tvResp, err := cached.TvAlternativeTitles(t.Context(), tmdb.TvAlternativeTitlesRequest{SeriesID: 456})
		require.NoError(t, err)
		assert.Len(t, tvResp.Results, 1)
	}

	assert.Equal(t, int32(1), movieCalls.Load())
	assert.Equal(t, int32(1), tvCalls.Load())
}
