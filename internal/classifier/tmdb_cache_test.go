package classifier

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/bitmagnet-io/bitmagnet/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-io/bitmagnet/internal/tmdb/mocks"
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

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			res, err := cached.SearchMovie(t.Context(), tmdb.SearchMovieRequest{
				Query:        "Inception",
				IncludeAdult: true,
			})
			require.NoError(t, err)
			require.Len(t, res.Results, 1)
			assert.Equal(t, int64(27205), res.Results[0].ID)
		}()
	}

	wg.Wait()
	assert.Equal(t, int32(1), calls.Load())
}
