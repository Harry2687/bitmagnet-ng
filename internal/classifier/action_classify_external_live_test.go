package classifier

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/external"
	classifier_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/mocks"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestArmigerLive_BatchAndWorkflow(t *testing.T) {
	t.Parallel()

	armigerURL := strings.TrimSpace(os.Getenv("ARMIGER_TEST_URL"))
	if armigerURL == "" {
		t.Skip("set ARMIGER_TEST_URL to run live Armiger connector integration test")
	}

	cfg := external.NewDefaultConfig()
	cfg.Enabled = true
	cfg.Name = "armiger"
	cfg.Protocol = external.ProtocolArmiger
	cfg.URL = armigerURL
	cfg.Timeout = 15 * time.Second
	cfg.BatchSize = 8
	cfg.MaxBatchWait = 100 * time.Millisecond
	cfg.OnError = external.OnErrorFail
	cfg.AllowPrePersist = true

	reg, err := external.NewRegistry(cfg, nil)
	require.NoError(t, err)

	client, ok := reg.Get("armiger")
	require.True(t, ok)

	sampleTorrents := []model.Torrent{
		{
			InfoHash:    protocol.MustParseID("1111111111111111111111111111111111111111"),
			Name:        "Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.H.265-FLUX.mkv",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mkv"),
			Size:        22_000_000_000,
			Sources: []model.TorrentsTorrentSource{
				{Source: "dht", Seeders: model.NewNullUint(150), Leechers: model.NewNullUint(20)},
			},
		},
		{
			InfoHash:    protocol.MustParseID("2222222222222222222222222222222222222222"),
			Name:        "[SubsPlease] Sousou no Frieren - 01 (1080p) [ABC12345].mkv",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mkv"),
			Size:        1_400_000_000,
			Sources: []model.TorrentsTorrentSource{
				{Source: "dht", Seeders: model.NewNullUint(80), Leechers: model.NewNullUint(5)},
			},
		},
		{
			InfoHash:    protocol.MustParseID("3333333333333333333333333333333333333333"),
			Name:        "Pink.Floyd.The.Dark.Side.Of.The.Moon.FLAC",
			FilesStatus: model.FilesStatusMulti,
			Size:        450_000_000,
			Files: []model.TorrentFile{
				{
					Index:     0,
					Path:      "01 - Speak to Me.flac",
					Extension: model.NewNullString("flac"),
					Size:      45_000_000,
				},
				{
					Index:     1,
					Path:      "02 - Breathe.flac",
					Extension: model.NewNullString("flac"),
					Size:      65_000_000,
				},
			},
		},
		{
			InfoHash:    protocol.MustParseID("4444444444444444444444444444444444444444"),
			Name:        "Brazzers.Hot.Scene.2024.XXX.1080p.mp4",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mp4"),
			Size:        1_800_000_000,
		},
		{
			InfoHash:    protocol.MustParseID("5555555555555555555555555555555555555555"),
			Name:        "Popular.Movie.2025.1080p.mkv.exe",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("exe"),
			Size:        15_000_000,
		},
	}

	outs := make([]external.Output, len(sampleTorrents))
	errs := make([]error, len(sampleTorrents))

	var wg sync.WaitGroup

	for i, tr := range sampleTorrents {
		wg.Add(1)

		go func(idx int, item model.Torrent) {
			defer wg.Done()

			outs[idx], errs[idx] = client.Classify(
				t.Context(),
				external.BuildInput(item, classification.Result{}),
			)
		}(i, tr)
	}

	wg.Wait()

	for i := range sampleTorrents {
		require.NoError(t, errs[i])
		t.Logf(
			"sample[%d] %s -> ct=%v title=%v year=%v ep=%v delete=%v tags=%v",
			i,
			sampleTorrents[i].Name,
			derefString(outs[i].ContentType),
			derefString(outs[i].BaseTitle),
			derefUint16(outs[i].Year),
			derefString(outs[i].Episodes),
			outs[i].Delete,
			outs[i].AddTags,
		)
	}

	require.NotNil(t, outs[0].ContentType)
	assert.Equal(t, "movie", *outs[0].ContentType)
	assert.Contains(t, outs[0].AddTags, "armiger-movie")

	require.NotNil(t, outs[1].ContentType)
	assert.Equal(t, "tv_show", *outs[1].ContentType)
	assert.Contains(t, outs[1].AddTags, "armiger-anime")

	require.NotNil(t, outs[2].ContentType)
	assert.Equal(t, "music", *outs[2].ContentType)
	assert.Contains(t, outs[2].AddTags, "armiger-music")

	require.NotNil(t, outs[3].ContentType)
	assert.Equal(t, "xxx", *outs[3].ContentType)
	assert.Contains(t, outs[3].AddTags, "armiger-xxx")

	assert.True(t, outs[4].Delete)

	t.Run("core workflow integrates Armiger tags, TMDB attachment, deletes, and pre_persist", func(t *testing.T) {
		t.Parallel()

		search := classifier_mocks.NewLocalSearch(t)
		tmdbClient := tmdb_mocks.NewClient(t)

		c := compiler{
			options: []compilerOption{
				compilerFeatures(defaultFeatures),
				celEnvOption,
			},
			dependencies: dependencies{
				search:              search,
				tmdbClient:          tmdbClient,
				externalClassifiers: reg,
			},
		}

		src, srcErr := yamlSourceProvider{rawSourceProvider: coreSourceProvider{}}.source()
		require.NoError(t, srcErr)

		runner, compileErr := c.Compile(src)
		require.NoError(t, compileErr)

		search.On(
			"ContentBySearch",
			mock.Anything,
			model.ContentTypeMovie,
			mock.AnythingOfType("string"),
			model.Year(2024),
		).Return(model.Content{}, classification.ErrUnmatched)

		tmdbClient.On(
			"SearchMovie",
			mock.Anything,
			mock.MatchedBy(func(req tmdb.SearchMovieRequest) bool {
				return req.Year == 2024 && strings.Contains(strings.ToLower(req.Query), "dune")
			}),
		).Return(tmdb.SearchMovieResponse{
			Results: []tmdb.SearchMovieResult{
				{ID: 693134, Title: "Dune: Part Two", ReleaseDate: "2024-02-27"},
			},
		}, nil)

		tmdbClient.On(
			"MovieDetails",
			mock.Anything,
			tmdb.MovieDetailsRequest{ID: 693134},
		).Return(tmdb.MovieDetailsResponse{
			ID:          693134,
			Title:       "Dune: Part Two",
			ReleaseDate: "2024-02-27",
		}, nil)

		flags := Flags{
			flagExternalClassifiersEnabled: true,
			"delete_xxx":                   true,
			"delete_content_types":         []any{"music", "xxx"},
		}

		movieRes, movieErr := runner.Run(t.Context(), "default", flags, sampleTorrents[0])
		require.NoError(t, movieErr)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), movieRes.ContentType)
		assert.Equal(t, model.NewNullString("Dune Part Two"), movieRes.BaseTitle)
		assert.Contains(t, movieRes.Tags, "armiger-movie")
		require.NotNil(t, movieRes.Content)
		assert.Equal(t, "693134", movieRes.Content.ID)

		animeRes, animeErr := runner.Run(
			t.Context(),
			"default",
			Flags{
				flagExternalClassifiersEnabled: true,
				"apis_enabled":                 false,
				"local_search_enabled":         false,
			},
			sampleTorrents[1],
		)
		require.NoError(t, animeErr)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), animeRes.ContentType)
		assert.Equal(t, model.NewNullString("Sousou no Frieren"), animeRes.BaseTitle)
		assert.Equal(t, model.Episodes{}.AddEpisode(1, 1), animeRes.Episodes)
		assert.Contains(t, animeRes.Tags, "armiger-anime")

		_, musicErr := runner.Run(t.Context(), "default", flags, sampleTorrents[2])
		require.ErrorIs(t, musicErr, classification.ErrDeleteTorrent)

		_, xxxErr := runner.Run(t.Context(), "default", flags, sampleTorrents[3])
		require.ErrorIs(t, xxxErr, classification.ErrDeleteTorrent)

		_, malwareErr := runner.Run(t.Context(), "default", flags, sampleTorrents[4])
		require.ErrorIs(t, malwareErr, classification.ErrDeleteTorrent)

		preFlags := Flags{
			flagExternalClassifiersEnabled: true,
			flagPrePersist:                 true,
			"apis_enabled":                 false,
			"local_search_enabled":         false,
		}
		_, preMalwareErr := runner.Run(t.Context(), "default", preFlags, sampleTorrents[4])
		require.ErrorIs(t, preMalwareErr, classification.ErrDeleteTorrent)
	})
}

func TestArmigerLive_StandaloneEndpoint(t *testing.T) {
	t.Parallel()

	standaloneURL := strings.TrimSpace(os.Getenv("ARMIGER_STANDALONE_TEST_URL"))
	if standaloneURL == "" {
		t.Skip("set ARMIGER_STANDALONE_TEST_URL to run live Armiger standalone HTTP test")
	}

	cfg := external.NewDefaultConfig()
	cfg.Enabled = true
	cfg.Name = "armiger-standalone"
	cfg.Protocol = external.ProtocolArmiger
	cfg.URL = standaloneURL
	cfg.Timeout = 15 * time.Second
	cfg.OnError = external.OnErrorFail

	reg, err := external.NewRegistry(cfg, nil)
	require.NoError(t, err)

	client, ok := reg.Get("armiger-standalone")
	require.True(t, ok)

	out, err := client.Classify(t.Context(), external.BuildInput(model.Torrent{
		InfoHash:    protocol.MustParseID("1111111111111111111111111111111111111111"),
		Name:        "Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.H.265-FLUX.mkv",
		FilesStatus: model.FilesStatusSingle,
		Extension:   model.NewNullString("mkv"),
		Size:        22_000_000_000,
	}, classification.Result{}))
	require.NoError(t, err)
	t.Logf(
		"standalone -> ct=%v title=%v year=%v ep=%v delete=%v tags=%v",
		derefString(out.ContentType),
		derefString(out.BaseTitle),
		derefUint16(out.Year),
		derefString(out.Episodes),
		out.Delete,
		out.AddTags,
	)

	require.NotNil(t, out.ContentType)
	assert.Equal(t, "movie", *out.ContentType)
	assert.Contains(t, out.AddTags, "armiger-movie")
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}

	return *p
}

func derefUint16(p *uint16) uint16 {
	if p == nil {
		return 0
	}

	return *p
}
