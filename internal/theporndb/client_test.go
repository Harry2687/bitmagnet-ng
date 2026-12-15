package theporndb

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

func TestClient_SearchCachesAndTransforms(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	httpClient := newTestHTTPClient(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "Bearer tpdb-token", r.Header.Get("Authorization"))
		assert.Equal(t, "2024-03-15", r.URL.Query().Get("date"))

		w.Header().Set("Content-Type", "application/json")

		payload := scenesResponse{
			Data: []Scene{
				{
					ID:          "scene-uuid-1",
					Title:       "Sample Scene",
					Description: "Scene description.",
					Date:        "2024-03-15",
					Duration:    1800,
					Poster:      "https://cdn.example.test/poster.jpg",
					URL:         "https://theporndb.net/scenes/scene-uuid-1",
					Site:        &Site{ID: json.RawMessage(`42`), Name: "Example Studio"},
					Performers: []Performer{
						{ID: json.RawMessage(`"perf-1"`), Name: "Performer One"},
					},
					Tags: []Tag{{ID: json.RawMessage(`7`), Name: "HD"}},
				},
			},
		}
		if err := json.NewEncoder(w).Encode(payload); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	c := NewClient(Config{
		Enabled:   true,
		BaseURL:   "https://tpdb.example.test",
		APIKey:    "tpdb-token",
		RateLimit: time.Millisecond,
	}, httpClient)

	d := model.Date{Year: 2024, Month: 3, Day: 15}

	scenes, err := c.SearchScenes(context.Background(), "Sample Scene", d)
	require.NoError(t, err)
	require.Len(t, scenes, 1)

	scenes2, err := c.SearchScenes(context.Background(), "Sample Scene", d)
	require.NoError(t, err)
	assert.Equal(t, scenes, scenes2)
	assert.Equal(t, int32(1), calls.Load())

	content, err := SceneToModel(scenes[0])
	require.NoError(t, err)
	assert.Equal(t, model.ContentTypeXxx, content.Type)
	assert.Equal(t, model.SourceThePornDB, content.Source)
	assert.Equal(t, "scene-uuid-1", content.ID)
	assert.Equal(t, model.Year(2024), content.ReleaseYear)
	assert.True(t, content.Adult.Bool)
	assert.Equal(t, uint16(30), content.Runtime.Uint16)
	assert.Len(t, content.Collections, 3)
	assert.Len(t, content.Attributes, 2)
}
