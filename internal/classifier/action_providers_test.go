package classifier

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	classifier_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/mocks"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/matchlab"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/omdb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/theporndb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type stubOmdbClient struct {
	byIDFn    func(context.Context, string) (omdb.TitleResponse, error)
	byTitleFn func(context.Context, string, model.ContentType, model.Year) (omdb.TitleResponse, error)
}

func (s *stubOmdbClient) GetByIMDbID(ctx context.Context, imdbID string) (omdb.TitleResponse, error) {
	if s.byIDFn == nil {
		return omdb.TitleResponse{}, omdb.ErrNotFound
	}

	return s.byIDFn(ctx, imdbID)
}

func (s *stubOmdbClient) SearchByTitle(
	ctx context.Context,
	title string,
	ct model.ContentType,
	year model.Year,
) (omdb.TitleResponse, error) {
	if s.byTitleFn == nil {
		return omdb.TitleResponse{}, omdb.ErrNotFound
	}

	return s.byTitleFn(ctx, title, ct, year)
}

type stubThePornDBClient struct {
	searchFn func(context.Context, string, model.Date) ([]theporndb.Scene, error)
}

func (s *stubThePornDBClient) SearchScenes(
	ctx context.Context,
	query string,
	date model.Date,
) ([]theporndb.Scene, error) {
	if s.searchFn == nil {
		return nil, theporndb.ErrNotFound
	}

	return s.searchFn(ctx, query, date)
}

type stubMatchLabClient struct {
	matchFn func(context.Context, matchlab.MatchRequest) (matchlab.MatchResponse, error)
}

func (s *stubMatchLabClient) Match(
	ctx context.Context,
	req matchlab.MatchRequest,
) (matchlab.MatchResponse, error) {
	if s.matchFn == nil {
		return matchlab.MatchResponse{}, matchlab.ErrNotFound
	}

	return s.matchFn(ctx, req)
}

func compileCoreWorkflowWithProviders(
	t *testing.T,
	omdbClient omdb.Client,
	theporndbClient theporndb.Client,
	matchlabClient matchlab.Client,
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
			search:          search,
			tmdbClient:      tmdbClient,
			omdbClient:      omdbClient,
			theporndbClient: theporndbClient,
			matchlabClient:  matchlabClient,
		},
	}

	source, err := yamlSourceProvider{rawSourceProvider: coreSourceProvider{}}.source()
	require.NoError(t, err)

	r, err := c.Compile(source)
	require.NoError(t, err)

	return r, search, tmdbClient
}

func TestOptionalMetadataProviders_EndToEnd(t *testing.T) {
	t.Parallel()

	t.Run("OMDb attaches by IMDb hint ID when TMDB is disabled", func(t *testing.T) {
		t.Parallel()

		omdbStub := &stubOmdbClient{
			byIDFn: func(_ context.Context, imdbID string) (omdb.TitleResponse, error) {
				assert.Equal(t, "tt0133093", imdbID)

				return omdb.TitleResponse{
					Title:    "The Matrix",
					Year:     "1999",
					IMDbID:   "tt0133093",
					Type:     string(model.ContentTypeMovie),
					Response: "True",
				}, nil
			},
		}

		runner, search, _ := compileCoreWorkflowWithProviders(t, omdbStub, nil, nil)

		search.On(
			"ContentByID",
			mock.Anything,
			model.ContentRef{Type: model.ContentTypeMovie, Source: model.SourceImdb, ID: "tt0133093"},
		).Return(model.Content{}, classification.ErrUnmatched)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{
				"tmdb_enabled":  false,
				flagOmdbEnabled: true,
			},
			model.Torrent{
				Name:        "The.Matrix.1999.1080p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        2000000000,
				Hint: model.TorrentHint{
					ContentType:   model.ContentTypeMovie,
					ContentSource: model.NewNullString(model.SourceImdb),
					ContentID:     model.NewNullString("tt0133093"),
				},
			},
		)
		require.NoError(t, err)
		require.NotNil(t, res.Content)
		assert.Equal(t, model.SourceOmdb, res.Content.Source)
		assert.Equal(t, "tt0133093", res.Content.ID)
		assert.Equal(t, "The Matrix", res.Content.Title)
	})

	t.Run("OMDb attaches by title search when TMDB misses", func(t *testing.T) {
		t.Parallel()

		omdbStub := &stubOmdbClient{
			byTitleFn: func(
				_ context.Context,
				title string,
				ct model.ContentType,
				year model.Year,
			) (omdb.TitleResponse, error) {
				assert.Equal(t, "Primer", title)
				assert.Equal(t, model.ContentTypeMovie, ct)
				assert.Equal(t, model.Year(2004), year)

				return omdb.TitleResponse{
					Title:    "Primer",
					Year:     "2004",
					IMDbID:   "tt0390384",
					Type:     string(model.ContentTypeMovie),
					Response: "True",
				}, nil
			},
		}

		runner, search, tmdbClient := compileCoreWorkflowWithProviders(t, omdbStub, nil, nil)

		search.On(
			"ContentBySearch",
			mock.Anything,
			model.ContentTypeMovie,
			"Primer",
			model.Year(2004),
		).Return(model.Content{}, classification.ErrUnmatched)

		tmdbClient.On(
			"SearchMovie",
			mock.Anything,
			tmdb.SearchMovieRequest{Query: "Primer", Year: 2004, IncludeAdult: true},
		).Return(tmdb.SearchMovieResponse{}, nil)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{flagOmdbEnabled: true},
			model.Torrent{
				Name:        "Primer.2004.1080p.BluRay.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1500000000,
			},
		)
		require.NoError(t, err)
		require.NotNil(t, res.Content)
		assert.Equal(t, model.SourceOmdb, res.Content.Source)
		assert.Equal(t, "tt0390384", res.Content.ID)
	})

	t.Run("MatchLab attaches anime with cross-provider IDs when TMDB is disabled", func(t *testing.T) {
		t.Parallel()

		matchlabStub := &stubMatchLabClient{
			matchFn: func(_ context.Context, req matchlab.MatchRequest) (matchlab.MatchResponse, error) {
				assert.Equal(t, "Sousou no Frieren", req.Title)

				return matchlab.MatchResponse{
					ID:    "ml-frieren",
					Type:  "tv_show",
					Title: "Frieren: Beyond Journey's End",
					Year:  2023,
					ExternalIDs: matchlab.ExternalIDs{
						TMDB:  "209867",
						IMDb:  "tt22248376",
						AniDB: "17617",
					},
				}, nil
			},
		}

		runner, search, _ := compileCoreWorkflowWithProviders(t, nil, nil, matchlabStub)

		search.On(
			"ContentBySearch",
			mock.Anything,
			model.ContentTypeTvShow,
			"Sousou no Frieren",
			model.Year(0),
		).Return(model.Content{}, classification.ErrUnmatched)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{
				"tmdb_enabled":      false,
				flagMatchLabEnabled: true,
			},
			model.Torrent{
				Name:        "[SubsPlease] Sousou no Frieren - 01 (1080p).mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1400000000,
			},
		)
		require.NoError(t, err)
		require.NotNil(t, res.Content)
		assert.Equal(t, model.SourceMatchLab, res.Content.Source)
		assert.Equal(t, "ml-frieren", res.Content.ID)
		anidbID, ok := res.Content.Identifier(model.SourceAniDB)
		assert.True(t, ok)
		assert.Equal(t, "17617", anidbID)
	})

	t.Run("ThePornDB attaches scene metadata for xxx torrents", func(t *testing.T) {
		t.Parallel()

		tpdbStub := &stubThePornDBClient{
			searchFn: func(_ context.Context, _ string, _ model.Date) ([]theporndb.Scene, error) {
				return []theporndb.Scene{
					{
						ID:    "scene-99",
						Title: "Brazzers XXX",
						Date:  "2024-05-01",
						Site:  &theporndb.Site{ID: json.RawMessage(`1`), Name: "Brazzers"},
					},
				}, nil
			},
		}

		runner, _, _ := compileCoreWorkflowWithProviders(t, nil, tpdbStub, nil)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{flagThePornDBEnabled: true},
			model.Torrent{
				Name:        "Brazzers.XXX.mp4",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mp4"),
				Size:        900000000,
			},
		)
		require.NoError(t, err)
		require.NotNil(t, res.Content)
		assert.Equal(t, model.ContentTypeXxx, res.Content.Type)
		assert.Equal(t, model.SourceThePornDB, res.Content.Source)
		assert.Equal(t, "scene-99", res.Content.ID)
	})
}

func TestConfigSourceProvider_OptionalProviderFlags(t *testing.T) {
	t.Parallel()

	cfg := NewDefaultConfig()
	cfg.Flags = Flags{
		flagOmdbEnabled:      true,
		flagThePornDBEnabled: true,
		flagMatchLabEnabled:  true,
	}

	disabledSrc, err := configSourceProvider{
		config:           cfg,
		tmdbEnabled:      true,
		omdbEnabled:      false,
		theporndbEnabled: false,
		matchlabEnabled:  false,
	}.source()
	require.NoError(t, err)
	assert.Equal(t, false, disabledSrc.Flags[flagOmdbEnabled])
	assert.Equal(t, false, disabledSrc.Flags[flagThePornDBEnabled])
	assert.Equal(t, false, disabledSrc.Flags[flagMatchLabEnabled])

	enabledSrc, err := configSourceProvider{
		config:           NewDefaultConfig(),
		tmdbEnabled:      true,
		omdbEnabled:      true,
		theporndbEnabled: true,
		matchlabEnabled:  true,
	}.source()
	require.NoError(t, err)
	assert.Equal(t, true, enabledSrc.Flags[flagOmdbEnabled])
	assert.Equal(t, true, enabledSrc.Flags[flagThePornDBEnabled])
	assert.Equal(t, true, enabledSrc.Flags[flagMatchLabEnabled])
}
