package classifier

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/llm"
	classifier_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/mocks"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type stubLLMClassifier struct {
	calls atomic.Int32
	fn    func(context.Context, llm.Input) (llm.Output, error)
}

func (s *stubLLMClassifier) Classify(ctx context.Context, in llm.Input) (llm.Output, error) {
	s.calls.Add(1)

	return s.fn(ctx, in)
}

func compileCoreWorkflowWithLLM(
	t *testing.T,
	llmClient llm.Classifier,
	minConf float64,
) (Runner, *classifier_mocks.LocalSearch, *tmdb_mocks.Client) {
	t.Helper()

	search := classifier_mocks.NewLocalSearch(t)
	tmdbClient := tmdb_mocks.NewClient(t)

	c := compiler{
		options: []compilerOption{
			compilerFeatures(defaultFeatures),
			celEnvOption,
		},
		dependencies: dependencies{
			search:           search,
			tmdbClient:       tmdbClient,
			llmClassifier:    llmClient,
			llmMinConfidence: minConf,
		},
	}

	source, err := yamlSourceProvider{rawSourceProvider: coreSourceProvider{}}.source()
	require.NoError(t, err)

	r, err := c.Compile(source)
	require.NoError(t, err)

	return r, search, tmdbClient
}

func TestClassifyLLMAction_EndToEndWorkflow(t *testing.T) {
	t.Parallel()

	t.Run("unknown torrent classified as movie attaches canonical TMDB content", func(t *testing.T) {
		t.Parallel()

		const movieTitle = "Spirited Away"

		stub := &stubLLMClassifier{
			fn: func(_ context.Context, _ llm.Input) (llm.Output, error) {
				return llm.Output{
					ContentType: "movie",
					Title:       movieTitle,
					Year:        2001,
					Languages:   []string{"ja"},
					Tags:        []string{"studio-ghibli"},
					Confidence:  0.94,
				}, nil
			},
		}

		runner, search, tmdbClient := compileCoreWorkflowWithLLM(t, stub, 0.7)

		search.On(
			"ContentBySearch",
			mock.Anything,
			model.ContentTypeMovie,
			movieTitle,
			model.Year(2001),
		).Return(model.Content{}, classification.ErrUnmatched)

		tmdbClient.On(
			"SearchMovie",
			mock.Anything,
			tmdb.SearchMovieRequest{
				Query:        movieTitle,
				Year:         2001,
				IncludeAdult: true,
			},
		).Return(tmdb.SearchMovieResponse{
			Results: []tmdb.SearchMovieResult{
				{ID: 129, Title: movieTitle, OriginalTitle: movieTitle},
			},
		}, nil)

		tmdbClient.On(
			"MovieDetails",
			mock.Anything,
			tmdb.MovieDetailsRequest{ID: 129},
		).Return(tmdb.MovieDetailsResponse{
			ID:            129,
			Title:         movieTitle,
			OriginalTitle: movieTitle,
			ReleaseDate:   "2001-07-20",
		}, nil)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{flagLLMEnabled: true},
			model.Torrent{
				Name:        "Mystery.Release.Pack.001",
				FilesStatus: model.FilesStatusNoInfo,
			},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(1), stub.calls.Load())
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), res.ContentType)
		assert.Equal(t, model.NewNullString(movieTitle), res.BaseTitle)
		assert.Equal(t, model.Year(2001), res.Date.Year)
		assert.Contains(t, res.Languages, model.Language("ja"))
		assert.Contains(t, res.Tags, "studio-ghibli")
		require.NotNil(t, res.Content)
		assert.Equal(t, "129", res.Content.ID)
	})

	t.Run("unknown torrent classified as non-video skips TMDB", func(t *testing.T) {
		t.Parallel()

		stub := &stubLLMClassifier{
			fn: func(_ context.Context, _ llm.Input) (llm.Output, error) {
				return llm.Output{
					ContentType: "game",
					Title:       "Hades",
					Tags:        []string{"indie", "INVALID TAG"},
					Confidence:  0.88,
				}, nil
			},
		}

		runner, _, _ := compileCoreWorkflowWithLLM(t, stub, 0.7)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{flagLLMEnabled: true},
			model.Torrent{
				Name:        "Hades.Complete.Repack",
				FilesStatus: model.FilesStatusNoInfo,
			},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(1), stub.calls.Load())
		assert.Equal(t, model.NewNullContentType(model.ContentTypeGame), res.ContentType)
		assert.Contains(t, res.Tags, "indie")
		assert.NotContains(t, res.Tags, "INVALID TAG")
		assert.Nil(t, res.Content)
	})

	t.Run("unattached tv_show low confidence does not re-query TMDB", func(t *testing.T) {
		t.Parallel()

		stub := &stubLLMClassifier{
			fn: func(_ context.Context, _ llm.Input) (llm.Output, error) {
				return llm.Output{
					ContentType: "tv_show",
					Title:       "Low Confidence Guess",
					Confidence:  0.4,
				}, nil
			},
		}

		runner, search, tmdbClient := compileCoreWorkflowWithLLM(t, stub, 0.7)

		search.On(
			"ContentBySearch",
			mock.Anything,
			model.ContentTypeTvShow,
			"Obscure Show",
			model.Year(0),
		).Return(model.Content{}, classification.ErrUnmatched).Once()

		tmdbClient.On(
			"SearchTv",
			mock.Anything,
			tmdb.SearchTvRequest{
				Query:        "Obscure Show",
				IncludeAdult: true,
			},
		).Return(tmdb.SearchTvResponse{}, nil).Once()

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{flagLLMEnabled: true},
			model.Torrent{
				Name:        "Obscure.Show.S01E01.1080p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        500000000,
			},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(1), stub.calls.Load())
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), res.ContentType)
		assert.Equal(t, model.NewNullString("Obscure Show"), res.BaseTitle)
		assert.Nil(t, res.Content)
	})

	t.Run("LLM error fails open and preserves existing result", func(t *testing.T) {
		t.Parallel()

		stub := &stubLLMClassifier{
			fn: func(_ context.Context, _ llm.Input) (llm.Output, error) {
				return llm.Output{}, errors.New("upstream LLM unavailable")
			},
		}

		runner, _, _ := compileCoreWorkflowWithLLM(t, stub, 0.7)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{flagLLMEnabled: true},
			model.Torrent{
				Name:        "Unclassified.Archive",
				FilesStatus: model.FilesStatusNoInfo,
			},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(1), stub.calls.Load())
		assert.False(t, res.ContentType.Valid)
	})

	t.Run("llm_enabled false or apis_enabled false never calls LLM", func(t *testing.T) {
		t.Parallel()

		stub := &stubLLMClassifier{
			fn: func(_ context.Context, _ llm.Input) (llm.Output, error) {
				return llm.Output{ContentType: "game", Confidence: 0.99}, nil
			},
		}

		runner, _, _ := compileCoreWorkflowWithLLM(t, stub, 0.7)

		_, err := runner.Run(
			context.Background(),
			"default",
			nil,
			model.Torrent{Name: "Default.Disabled", FilesStatus: model.FilesStatusNoInfo},
		)
		require.NoError(t, err)

		_, err = runner.Run(
			context.Background(),
			"default",
			Flags{webhookTestFlagAPIsEnabled: false, flagLLMEnabled: true},
			model.Torrent{Name: "APIs.Disabled", FilesStatus: model.FilesStatusNoInfo},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(0), stub.calls.Load())
	})
}

func TestConfigSourceProvider_LLMEnabledFlag(t *testing.T) {
	t.Parallel()

	disabledCfg := NewDefaultConfig()
	disabledCfg.Flags = map[string]any{flagLLMEnabled: true}

	srcDisabled, err := configSourceProvider{config: disabledCfg, tmdbEnabled: true}.source()
	require.NoError(t, err)
	assert.Equal(t, false, srcDisabled.Flags[flagLLMEnabled])

	enabledCfg := NewDefaultConfig()
	enabledCfg.LLM.Enabled = true

	srcEnabled, err := configSourceProvider{config: enabledCfg, tmdbEnabled: true}.source()
	require.NoError(t, err)
	assert.Equal(t, true, srcEnabled.Flags[flagLLMEnabled])
}
