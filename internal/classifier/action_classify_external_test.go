package classifier

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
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
	"github.com/xeipuuv/gojsonschema"
	"gopkg.in/yaml.v3"
)

func compileCoreWorkflowWithExternal(
	t *testing.T,
	cfg external.Config,
	httpClient *http.Client,
) (Runner, *classifier_mocks.LocalSearch, *tmdb_mocks.Client) {
	t.Helper()

	search := classifier_mocks.NewLocalSearch(t)
	tmdbClient := tmdb_mocks.NewClient(t)

	reg, err := external.NewRegistry(cfg, httpClient)
	require.NoError(t, err)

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

	source, err := yamlSourceProvider{rawSourceProvider: coreSourceProvider{}}.source()
	require.NoError(t, err)

	r, err := c.Compile(source)
	require.NoError(t, err)

	return r, search, tmdbClient
}

func TestClassifyExternalAction_CoreWorkflowIntegration(t *testing.T) {
	t.Parallel()

	t.Run("armiger reclassifies movie, provides spanBio title for TMDB, and skips LLM", func(t *testing.T) {
		t.Parallel()

		const cleanTitle = "Spirited Away"

		var armigerCalls atomic.Int32

		httpClient := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
			armigerCalls.Add(1)

			defer func() {
				_ = r.Body.Close()
			}()

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"actions": [{
					"infoHash": "0123456789abcdef0123456789abcdef01234567",
					"action": "tag",
					"contentType": "movie",
					"tags": ["armiger-movie", "armiger-lang-japanese"],
					"spanBio": {"title": "Spirited Away", "year": 2001}
				}]
			}`))
		})

		cfg := external.NewDefaultConfig()
		cfg.Enabled = true
		cfg.Name = "armiger"
		cfg.Protocol = external.ProtocolArmiger
		cfg.URL = "http://armiger-ultra:8096"
		cfg.BatchSize = 1

		runner, search, tmdbClient := compileCoreWorkflowWithExternal(t, cfg, httpClient)

		search.On(
			"ContentBySearch",
			mock.Anything,
			model.ContentTypeMovie,
			cleanTitle,
			model.Year(2001),
		).Return(model.Content{}, classification.ErrUnmatched)

		tmdbClient.On(
			"SearchMovie",
			mock.Anything,
			tmdb.SearchMovieRequest{
				Query:        cleanTitle,
				Year:         2001,
				IncludeAdult: true,
			},
		).Return(tmdb.SearchMovieResponse{
			Results: []tmdb.SearchMovieResult{
				{ID: 129, Title: cleanTitle, OriginalTitle: cleanTitle},
			},
		}, nil)

		tmdbClient.On(
			"MovieDetails",
			mock.Anything,
			tmdb.MovieDetailsRequest{ID: 129},
		).Return(tmdb.MovieDetailsResponse{
			ID:          129,
			Title:       cleanTitle,
			ReleaseDate: "2001-07-20",
		}, nil)

		res, err := runner.Run(
			t.Context(),
			"default",
			Flags{flagExternalClassifiersEnabled: true},
			model.Torrent{
				InfoHash:    protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"),
				Name:        "Mystery.Release.Pack.001",
				FilesStatus: model.FilesStatusNoInfo,
			},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(1), armigerCalls.Load())
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), res.ContentType)
		assert.Equal(t, model.NewNullString(cleanTitle), res.BaseTitle)
		assert.Equal(t, model.Year(2001), res.Date.Year)
		assert.Contains(t, res.Tags, "armiger-movie")
		assert.Contains(t, res.Tags, "armiger-lang-japanese")
		require.NotNil(t, res.Content)
		assert.Equal(t, "129", res.Content.ID)
	})

	t.Run("reclassified xxx or music deletes early without querying TMDB", func(t *testing.T) {
		t.Parallel()

		httpClient := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				_ = r.Body.Close()
			}()

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"actions": [{
					"infoHash": "0123456789abcdef0123456789abcdef01234567",
					"action": "tag",
					"contentType": "xxx",
					"tags": ["armiger-xxx"],
					"spanBio": {"title": "Should Not Hit TMDB", "year": 2024}
				}]
			}`))
		})

		cfg := external.NewDefaultConfig()
		cfg.Enabled = true
		cfg.Protocol = external.ProtocolArmiger
		cfg.URL = "http://armiger-ultra:8096"
		cfg.BatchSize = 1

		runner, _, _ := compileCoreWorkflowWithExternal(t, cfg, httpClient)

		_, err := runner.Run(
			t.Context(),
			"default",
			Flags{
				flagExternalClassifiersEnabled: true,
				"delete_xxx":                   true,
			},
			model.Torrent{
				InfoHash:    protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"),
				Name:        "Misleading.Movie.Name.2024.1080p.mp4",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mp4"),
				Size:        1_500_000_000,
			},
		)
		require.ErrorIs(t, err, classification.ErrDeleteTorrent)
	})

	t.Run("pre_persist respects allow_pre_persist per provider", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		httpClient := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"index":0,"delete":true}]}`))
		})

		disabledPreCfg := external.NewDefaultConfig()
		disabledPreCfg.Enabled = true
		disabledPreCfg.URL = "https://sidecar.example.test/classify"
		disabledPreCfg.BatchSize = 1
		disabledPreCfg.AllowPrePersist = false

		disabledRunner, _, _ := compileCoreWorkflowWithExternal(t, disabledPreCfg, httpClient)

		_, err := disabledRunner.Run(
			t.Context(),
			"default",
			Flags{
				flagExternalClassifiersEnabled: true,
				flagPrePersist:                 true,
				"apis_enabled":                 false,
				"local_search_enabled":         false,
			},
			model.Torrent{Name: "Safe.Without.PrePersist", FilesStatus: model.FilesStatusNoInfo},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(0), calls.Load())

		enabledPreCfg := external.NewDefaultConfig()
		enabledPreCfg.Enabled = true
		enabledPreCfg.URL = "https://sidecar.example.test/classify"
		enabledPreCfg.BatchSize = 1
		enabledPreCfg.AllowPrePersist = true

		enabledRunner, _, _ := compileCoreWorkflowWithExternal(t, enabledPreCfg, httpClient)

		_, err = enabledRunner.Run(
			t.Context(),
			"default",
			Flags{
				flagExternalClassifiersEnabled: true,
				flagPrePersist:                 true,
				"apis_enabled":                 false,
				"local_search_enabled":         false,
			},
			model.Torrent{Name: "Drop.In.PrePersist", FilesStatus: model.FilesStatusNoInfo},
		)
		require.ErrorIs(t, err, classification.ErrDeleteTorrent)
		assert.Equal(t, int32(1), calls.Load())
	})
}

func TestClassifyExternalAction_FormsAndJSONSchema(t *testing.T) {
	t.Parallel()

	schemaJSON, err := DefaultJSONSchema().MarshalJSON()
	require.NoError(t, err)

	docYAML := `
$schema: "https://bitmagnet-ng.github.io/schemas/classifier-1.0.json"
workflows:
  all_forms:
    - classify_external
    - classify_external: armiger
    - classify_external:
        provider: custom
        on_error: ignore
        min_confidence: 0.75
        overwrite_content_type: true
        overwrite_base_title: false
        allow_pre_persist: true
`

	var doc any

	require.NoError(t, yaml.Unmarshal([]byte(docYAML), &doc))

	docJSON, err := json.Marshal(doc)
	require.NoError(t, err)

	res, err := gojsonschema.Validate(
		gojsonschema.NewBytesLoader(schemaJSON),
		gojsonschema.NewBytesLoader(docJSON),
	)
	require.NoError(t, err)
	assert.True(t, res.Valid(), "schema errors: %v", res.Errors())

	var compiledSrc Source

	dec, err := newDecoder(&compiledSrc)
	require.NoError(t, err)
	require.NoError(t, dec.Decode(doc))

	httpClient := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"index":0,"add_tags":["custom-ok"],"confidence":0.9}]}`))
	})

	cfg := external.NewDefaultConfig()
	cfg.Providers = []external.ProviderConfig{
		{
			Name:      "armiger",
			Protocol:  external.ProtocolBitmagnet,
			URL:       "https://armiger.example.test/classify",
			BatchSize: 1,
			Timeout:   time.Second,
		},
		{
			Name:      "custom",
			Protocol:  external.ProtocolBitmagnet,
			URL:       "https://custom.example.test/classify",
			BatchSize: 1,
			Timeout:   time.Second,
		},
	}

	reg, err := external.NewRegistry(cfg, httpClient)
	require.NoError(t, err)

	c := compiler{
		options: []compilerOption{
			compilerFeatures(defaultFeatures),
			celEnvOption,
		},
		dependencies: dependencies{
			externalClassifiers: reg,
		},
	}

	runner, err := c.Compile(compiledSrc)
	require.NoError(t, err)

	out, err := runner.Run(
		t.Context(),
		"all_forms",
		Flags{flagExternalClassifiersEnabled: true},
		model.Torrent{Name: "Test.Torrent"},
	)
	require.NoError(t, err)
	assert.Contains(t, out.Tags, "custom-ok")
}

func TestClassifyExternalAction_DeleteTags(t *testing.T) {
	t.Parallel()

	httpClient := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"actions": [{
				"infoHash": "0123456789abcdef0123456789abcdef01234567",
				"action": "tag",
				"contentType": "movie",
				"mondrianPassed": false,
				"tags": ["armiger-movie", "armiger-lang-english"]
			}]
		}`))
	})

	cfg := external.NewDefaultConfig()
	cfg.Enabled = true
	cfg.Protocol = external.ProtocolArmiger
	cfg.URL = "http://armiger-ultra:8096"
	cfg.BatchSize = 1
	cfg.AllowPrePersist = true
	cfg.DeleteTags = []string{"armiger-mondrian-failed"}

	runner, _, _ := compileCoreWorkflowWithExternal(t, cfg, httpClient)

	_, err := runner.Run(
		t.Context(),
		"default",
		Flags{
			flagExternalClassifiersEnabled: true,
			flagPrePersist:                 true,
			"apis_enabled":                 false,
			"local_search_enabled":         false,
		},
		model.Torrent{
			InfoHash:    protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"),
			Name:        "Sample.Bait.Movie.2026.mkv",
			FilesStatus: model.FilesStatusNoInfo,
		},
	)
	require.ErrorIs(t, err, classification.ErrDeleteTorrent)
}

func TestClassifyExternalAction_ReplaceTagPrefixes(t *testing.T) {
	t.Parallel()

	t.Run("records configured replace_tag_prefixes on successful classification", func(t *testing.T) {
		t.Parallel()

		httpClient := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"index":0,"add_tags":["ext-fresh"]}]}`))
		})

		cfg := external.NewDefaultConfig()
		cfg.Enabled = true
		cfg.URL = "https://sidecar.example.test/classify"
		cfg.BatchSize = 1
		cfg.ReplaceTagPrefixes = []string{"Ext-"}

		runner, _, _ := compileCoreWorkflowWithExternal(t, cfg, httpClient)

		out, err := runner.Run(
			t.Context(),
			"default",
			Flags{
				flagExternalClassifiersEnabled: true,
				"apis_enabled":                 false,
				"local_search_enabled":         false,
			},
			model.Torrent{Name: "Test.Torrent"},
		)
		require.NoError(t, err)
		assert.Contains(t, out.Tags, "ext-fresh")
		assert.Contains(t, out.RemoveTagPrefixes, "ext-")
	})

	t.Run("does not wipe prefixes when provider errors with on_error ignore", func(t *testing.T) {
		t.Parallel()

		httpClient := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})

		cfg := external.NewDefaultConfig()
		cfg.Enabled = true
		cfg.URL = "https://sidecar.example.test/classify"
		cfg.BatchSize = 1
		cfg.OnError = external.OnErrorIgnore
		cfg.ReplaceTagPrefixes = []string{"ext-"}

		runner, _, _ := compileCoreWorkflowWithExternal(t, cfg, httpClient)

		out, err := runner.Run(
			t.Context(),
			"default",
			Flags{
				flagExternalClassifiersEnabled: true,
				"apis_enabled":                 false,
				"local_search_enabled":         false,
			},
			model.Torrent{Name: "Test.Torrent"},
		)
		require.NoError(t, err)
		assert.Empty(t, out.RemoveTagPrefixes)
	})
}
