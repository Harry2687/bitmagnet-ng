package matchlab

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

func TestClient_MatchCachesAndTransforms(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	httpClient := newTestHTTPClient(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "Bearer ml-key", r.Header.Get("Authorization"))
		assert.Equal(t, "/v1/match", r.URL.Path)
		assert.Equal(t, "Sousou no Frieren", r.URL.Query().Get("title"))

		w.Header().Set("Content-Type", "application/json")

		payload := MatchResponse{
			ID:               "ml-209867",
			Type:             "tv_show",
			Title:            "Frieren: Beyond Journey's End",
			OriginalTitle:    "Sousou no Frieren",
			ReleaseDate:      "2023-09-29",
			OriginalLanguage: "ja",
			PosterURL:        "https://img.example.test/frieren.jpg",
			Genres:           []string{"Animation", "Fantasy"},
			ExternalIDs: ExternalIDs{
				TMDB:  "209867",
				IMDb:  "tt22248376",
				TVDB:  "424536",
				AniDB: "17617",
			},
			Confidence: 0.98,
		}
		if err := json.NewEncoder(w).Encode(payload); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	c := NewClient(Config{
		Enabled:   true,
		BaseURL:   "https://matchlab.example.test",
		APIKey:    "ml-key",
		RateLimit: time.Millisecond,
	}, httpClient)

	req := MatchRequest{
		Title:       "Sousou no Frieren",
		RawName:     "[SubsPlease] Sousou no Frieren - 01 (1080p).mkv",
		ContentType: model.ContentTypeTvShow,
	}

	first, err := c.Match(context.Background(), req)
	require.NoError(t, err)

	second, err := c.Match(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, first, second)
	assert.Equal(t, int32(1), calls.Load())

	content, err := MatchToModel(first, model.ContentTypeTvShow)
	require.NoError(t, err)
	assert.Equal(t, model.ContentTypeTvShow, content.Type)
	assert.Equal(t, model.SourceMatchLab, content.Source)
	assert.Equal(t, "ml-209867", content.ID)
	assert.Equal(t, model.Year(2023), content.ReleaseYear)
	assert.Equal(t, model.Language("ja"), content.OriginalLanguage.Language)
	assert.Len(t, content.Collections, 2)
	assert.Len(t, content.Attributes, 5)
}
