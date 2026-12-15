package omdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newTestHTTPClient(handler http.HandlerFunc) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler(rec, r)
			resp := rec.Result()
			resp.Request = r

			return resp, nil
		}),
	}
}

func TestClient_LookupCachesAndTransforms(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	httpClient := newTestHTTPClient(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "secret-key", r.URL.Query().Get("apikey"))

		w.Header().Set("Content-Type", "application/json")

		resp := TitleResponse{
			Title:      "Spirited Away",
			Year:       "2001",
			Released:   "28 Mar 2003",
			Runtime:    "125 min",
			Genre:      "Animation, Adventure, Family",
			Plot:       "A young girl enters a spirit world.",
			Language:   "Japanese, English",
			Poster:     "https://img.example.test/poster.jpg",
			IMDbRating: "8.6",
			IMDbVotes:  "850,123",
			IMDbID:     "tt0245429",
			Type:       "movie",
			Response:   "True",
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	c := NewClient(Config{
		Enabled:   true,
		BaseURL:   "https://omdb.example.test",
		APIKey:    "secret-key",
		RateLimit: time.Millisecond,
	}, httpClient)

	first, err := c.GetByIMDbID(context.Background(), "tt0245429")
	require.NoError(t, err)

	second, err := c.GetByIMDbID(context.Background(), "tt0245429")
	require.NoError(t, err)
	assert.Equal(t, first, second)
	assert.Equal(t, int32(1), calls.Load())

	content, err := TitleResponseToModel(first)
	require.NoError(t, err)
	assert.Equal(t, model.ContentTypeMovie, content.Type)
	assert.Equal(t, model.SourceOmdb, content.Source)
	assert.Equal(t, "tt0245429", content.ID)
	assert.Equal(t, "Spirited Away", content.Title)
	assert.Equal(t, model.Year(2003), content.ReleaseYear)
	assert.Equal(t, uint16(125), content.Runtime.Uint16)
	assert.Equal(t, uint(850123), content.VoteCount.Uint)
	assert.Equal(t, model.Language("ja"), content.OriginalLanguage.Language)
	assert.Len(t, content.Collections, 3)
	assert.Len(t, content.Attributes, 2)
}

func TestClient_NotFoundIsCached(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	httpClient := newTestHTTPClient(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)

		resp := TitleResponse{
			Response: "False",
			Error:    "Movie not found!",
		}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	c := NewClient(Config{
		Enabled:   true,
		BaseURL:   "https://omdb.example.test",
		APIKey:    "key",
		RateLimit: time.Millisecond,
	}, httpClient)

	_, err := c.SearchByTitle(context.Background(), "Missing Movie", model.ContentTypeMovie, 2024)
	require.ErrorIs(t, err, ErrNotFound)

	_, err = c.SearchByTitle(context.Background(), "Missing Movie", model.ContentTypeMovie, 2024)
	require.ErrorIs(t, err, ErrNotFound)
	assert.Equal(t, int32(1), calls.Load())
}
