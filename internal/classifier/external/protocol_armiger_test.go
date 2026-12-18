package external

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArmigerBatchProtocol(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	var capturedReq armigerConnectorRequest

	hashMovie := "0123456789abcdef0123456789abcdef01234567"
	hashTV := "abcdef0123456789abcdef0123456789abcdef01"
	hashMalware := "fedcba9876543210fedcba9876543210fedcba98"

	httpClient := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		defer func() {
			_ = r.Body.Close()
		}()

		if r.URL.Path != "/v1/bitmagnet/classify" {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		err := json.NewDecoder(r.Body).Decode(&capturedReq)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"total": 3,
			"deletedCount": 1,
			"actions": [
				{
					"infoHash": "` + hashTV + `",
					"action": "tag",
					"contentType": "tv_show",
					"armigerCategory": "tv_show",
					"tags": ["armiger-tv-show", "armiger-lang-english", "armiger-viability-alive-viable"],
					"spanBio": {"title": "Andor", "year": "2022", "episode": "S01E01"}
				},
				{
					"infoHash": "` + hashMalware + `",
					"action": "delete",
					"reason": "disguised_executable",
					"category": "movie"
				},
				{
					"infoHash": "` + hashMovie + `",
					"action": "tag",
					"contentType": "movie",
					"armigerCategory": "movie",
					"tags": ["armiger-movie", "armiger-lang-english"],
					"spanBio": {"title": "Dune Part Two", "year": 2024, "episode": null}
				}
			]
		}`))
	})

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.Name = "armiger"
	cfg.Protocol = ProtocolArmiger
	cfg.URL = "http://armiger-ultra:8096"
	cfg.BatchSize = 3
	cfg.MaxBatchWait = 200 * time.Millisecond

	reg, err := NewRegistry(cfg, httpClient)
	require.NoError(t, err)

	client, ok := reg.Get("armiger")
	require.True(t, ok)

	torrents := []model.Torrent{
		{
			InfoHash:   protocol.MustParseID(hashMovie),
			Name:       "Dune.Part.Two.2024.2160p.mkv",
			Size:       20_000_000_000,
			FilesCount: model.NewNullUint(1),
			Sources: []model.TorrentsTorrentSource{
				{Source: "dht", Seeders: model.NewNullUint(120), Leechers: model.NewNullUint(14)},
			},
			Files: []model.TorrentFile{{Path: "Dune.Part.Two.2024.2160p.mkv", Size: 20_000_000_000}},
		},
		{
			InfoHash: protocol.MustParseID(hashTV),
			Name:     "Andor.S01E01.1080p.mkv",
			Size:     2_000_000_000,
		},
		{
			InfoHash: protocol.MustParseID(hashMalware),
			Name:     "Movie.2025.mkv.exe",
			Size:     15_000_000,
		},
	}

	outs := make([]Output, len(torrents))
	errs := make([]error, len(torrents))

	var wg sync.WaitGroup

	for i, tr := range torrents {
		wg.Add(1)

		go func(idx int, item model.Torrent) {
			defer wg.Done()

			outs[idx], errs[idx] = client.Classify(t.Context(), BuildInput(item, classification.Result{}))
		}(i, tr)
	}

	wg.Wait()

	assert.Equal(t, int32(1), calls.Load())
	assert.False(t, capturedReq.ApplyMutations)
	assert.Len(t, capturedReq.Torrents, 3)

	require.NoError(t, errs[0])
	require.NotNil(t, outs[0].ContentType)
	assert.Equal(t, "movie", *outs[0].ContentType)
	require.NotNil(t, outs[0].BaseTitle)
	assert.Equal(t, "Dune Part Two", *outs[0].BaseTitle)
	require.NotNil(t, outs[0].Year)
	assert.Equal(t, uint16(2024), *outs[0].Year)
	assert.Nil(t, outs[0].Episodes)
	assert.Equal(t, []string{"armiger-movie", "armiger-lang-english"}, outs[0].AddTags)
	assert.Equal(t, []string{armigerTagPrefix}, outs[0].RemoveTagPrefixes)

	require.NoError(t, errs[1])
	require.NotNil(t, outs[1].ContentType)
	assert.Equal(t, "tv_show", *outs[1].ContentType)
	require.NotNil(t, outs[1].Year)
	assert.Equal(t, uint16(2022), *outs[1].Year)
	require.NotNil(t, outs[1].Episodes)
	assert.Equal(t, "S01E01", *outs[1].Episodes)

	require.NoError(t, errs[2])
	assert.True(t, outs[2].Delete)
}

func TestArmigerStandaloneProtocol(t *testing.T) {
	t.Parallel()

	var capturedReq armigerStandaloneRequest

	httpClient := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			_ = r.Body.Close()
		}()

		if r.URL.Path != "/v1/classify" {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		err := json.NewDecoder(r.Body).Decode(&capturedReq)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"category": "course",
			"adult": "non_adult",
			"junk": "clean",
			"anime": "anime",
			"english_subs": "has_eng_subs",
			"lang": "japanese",
			"title_language": "non_english_title",
			"swarm_viability": {"viability_tier": "alive_viable"},
			"honeypot_trap": {"is_honeypot_trap": false},
			"csam_safety": {"is_safe": true},
			"heads": {
				"anime": {"anime_dub_status": "subbed_only"},
				"span_bio": {"title": "Frieren", "year": 2023, "episode": "01"}
			}
		}`))
	})

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.Protocol = ProtocolArmiger
	cfg.URL = "http://armiger-standalone:8096/v1/classify"

	reg, err := NewRegistry(cfg, httpClient)
	require.NoError(t, err)

	c, _ := reg.Get("default")
	out, err := c.Classify(t.Context(), BuildInput(model.Torrent{
		InfoHash: protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"),
		Name:     "[SubsPlease] Frieren - 01 (1080p).mkv",
		Size:     1_400_000_000,
		Sources: []model.TorrentsTorrentSource{
			{Source: "dht", Seeders: model.NewNullUint(55), Leechers: model.NewNullUint(4)},
		},
	}, classification.Result{}))
	require.NoError(t, err)

	assert.True(t, capturedReq.Swarm.TrackerKnown)
	assert.Equal(t, uint(55), capturedReq.Swarm.TrackerSeeders)
	require.NotNil(t, out.ContentType)
	assert.Equal(t, "ebook", *out.ContentType)
	require.NotNil(t, out.BaseTitle)
	assert.Equal(t, "Frieren", *out.BaseTitle)
	require.NotNil(t, out.Year)
	assert.Equal(t, uint16(2023), *out.Year)
	assert.Contains(t, out.AddTags, "armiger-course")
	assert.Contains(t, out.AddTags, "armiger-anime")
	assert.Contains(t, out.AddTags, "armiger-dub-subbed-only")
	assert.Contains(t, out.AddTags, "armiger-eng-subs")
	assert.Contains(t, out.AddTags, "armiger-viability-alive-viable")
	assert.Equal(t, []string{armigerTagPrefix}, out.RemoveTagPrefixes)
}

func TestArmigerMondrianJunkAndDisguisedSignals(t *testing.T) {
	t.Parallel()

	t.Run("batch endpoint emits armiger-mondrian-failed only when mondrianPassed is false", func(t *testing.T) {
		t.Parallel()

		failed := mapArmigerAction(armigerAction{
			Action:         "tag",
			ContentType:    "movie",
			Tags:           []string{"armiger-movie"},
			MondrianPassed: new(false),
		})
		assert.False(t, failed.Delete)
		assert.Equal(t, []string{"armiger-movie", armigerTagMondrianFailed}, failed.AddTags)

		passed := mapArmigerAction(armigerAction{
			Action:         "tag",
			ContentType:    "movie",
			Tags:           []string{"armiger-movie"},
			MondrianPassed: new(true),
		})
		assert.Equal(t, []string{"armiger-movie"}, passed.AddTags)
	})

	t.Run("standalone endpoint tags junk and mondrian_passed=false and deletes disguised_executable", func(t *testing.T) {
		t.Parallel()

		junkOut := mapArmigerStandalone(armigerStandaloneResponse{
			Category:       "movie",
			Adult:          "non_adult",
			Junk:           "junk",
			MondrianPassed: new(false),
			Lang:           "english",
			CSAMSafety:     armigerCSAMSafety{IsSafe: true},
		})
		assert.False(t, junkOut.Delete)
		assert.Contains(t, junkOut.AddTags, armigerTagJunk)
		assert.Contains(t, junkOut.AddTags, armigerTagMondrianFailed)

		execOut := mapArmigerStandalone(armigerStandaloneResponse{
			Category:            "movie",
			DisguisedExecutable: true,
			CSAMSafety:          armigerCSAMSafety{IsSafe: true},
		})
		assert.True(t, execOut.Delete)
	})
}
