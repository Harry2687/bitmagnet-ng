package classifier

import (
	"context"
	"fmt"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	classifier_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/mocks"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestClassifier(t *testing.T) {
	t.Parallel()

	const (
		flagAPIsEnabled        = "apis_enabled"
		flagLocalSearchEnabled = "local_search_enabled"
	)

	matchContext := mock.MatchedBy(func(ctx any) bool {
		_, ok := ctx.(context.Context)
		return ok
	})

	const (
		localizedTitle       = "Film Localise"
		frierenTitle         = "Sousou no Frieren"
		frierenOriginalTitle = "Sōsō no Frieren"
	)

	testCases := []struct {
		torrent      model.Torrent
		flags        Flags
		tmdbLanguage string
		prepareMocks func(mocks testClassifierMocks)
		expected     classification.Result
		expectedErr  error
	}{
		{
			torrent: model.Torrent{
				Name:        "The Regular Movie (2000).mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1000000000,
			},
			prepareMocks: func(mocks testClassifierMocks) {
				mocks.search.On(
					"ContentBySearch",
					matchContext,
					model.ContentTypeMovie,
					"The Regular Movie",
					model.Year(2000),
				).
					Return(model.Content{}, classification.ErrUnmatched)
				mocks.tmdbClient.On(
					"SearchMovie",
					matchContext,
					tmdb.SearchMovieRequest{
						Query:        "The Regular Movie",
						Year:         2000,
						IncludeAdult: true,
					},
				).
					Return(tmdb.SearchMovieResponse{}, nil)
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType: model.NewNullContentType(model.ContentTypeMovie),
					BaseTitle:   model.NewNullString("The Regular Movie"),
					Date: model.Date{
						Year: 2000,
					},
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "The Regular Local Movie (2000).mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1000000000,
			},
			prepareMocks: func(mocks testClassifierMocks) {
				mocks.search.On(
					"ContentBySearch",
					matchContext,
					model.ContentTypeMovie,
					"The Regular Local Movie",
					model.Year(2000),
				).
					Return(model.Content{
						Type:        model.ContentTypeMovie,
						Source:      "local",
						ID:          "123",
						Title:       "The Regular Local Movie",
						ReleaseYear: 2000,
					}, nil)
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType: model.NewNullContentType(model.ContentTypeMovie),
					BaseTitle:   model.NewNullString("The Regular Local Movie"),
					Date: model.Date{
						Year: 2000,
					},
				},
				Content: &model.Content{
					Type:        model.ContentTypeMovie,
					Source:      "local",
					ID:          "123",
					Title:       "The Regular Local Movie",
					ReleaseYear: 2000,
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "The Regular TMDB Movie (2000).mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1000000000,
			},
			prepareMocks: func(mocks testClassifierMocks) {
				mocks.search.On(
					"ContentBySearch",
					matchContext,
					model.ContentTypeMovie,
					"The Regular TMDB Movie",
					model.Year(2000),
				).
					Return(model.Content{}, classification.ErrUnmatched)
				mocks.tmdbClient.On(
					"SearchMovie",
					matchContext,
					tmdb.SearchMovieRequest{
						Query:        "The Regular TMDB Movie",
						Year:         2000,
						IncludeAdult: true,
					},
				).
					Return(tmdb.SearchMovieResponse{
						Results: []tmdb.SearchMovieResult{
							{
								ID:          123,
								Title:       "The Regular TMDB Movie",
								ReleaseDate: "2000-01-01",
							},
						},
					}, nil)
				mocks.tmdbClient.On(
					"MovieDetails",
					matchContext,
					tmdb.MovieDetailsRequest{
						ID: 123,
					},
				).
					Return(tmdb.MovieDetailsResponse{
						ID:            123,
						Title:         "The Regular TMDB Movie",
						OriginalTitle: "The Regular TMDB Movie Original",
						ReleaseDate:   "2000-01-01",
					}, nil)
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType: model.NewNullContentType(model.ContentTypeMovie),
					BaseTitle:   model.NewNullString("The Regular TMDB Movie"),
					Date: model.Date{
						Year: 2000,
					},
				},
				Content: &model.Content{
					Type:   model.ContentTypeMovie,
					Source: "tmdb",
					ID:     "123",
					Title:  "The Regular TMDB Movie",
					ReleaseDate: model.Date{
						Year:  2000,
						Month: 1,
						Day:   1,
					},
					ReleaseYear:   2000,
					Adult:         model.NewNullBool(false),
					OriginalTitle: model.NewNullString("The Regular TMDB Movie Original"),
					Popularity:    model.NewNullFloat32(0),
					VoteAverage:   model.NewNullFloat32(0),
					VoteCount:     model.NewNullUint(0),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "The XXX Movie 1080p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1000000000,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeXxx),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Some.Movie.2000.SVCD",
				FilesStatus: model.FilesStatusMulti,
				Size:        800000000,
				Files: []model.TorrentFile{
					{
						Index:     0,
						Path:      "movie.bin",
						Extension: model.NewNullString("bin"),
						Size:      799000000,
					},
					{
						Index:     1,
						Path:      "movie.cue",
						Extension: model.NewNullString("cue"),
						Size:      1000,
					},
				},
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{},
		},
		{
			torrent: model.Torrent{
				Name:        "Sex.Education.S01E01.1080p.BluRay.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1500000000,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeTvShow),
					BaseTitle:       model.NewNullString("Sex Education"),
					Episodes:        model.Episodes{}.AddEpisode(1, 1),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
					VideoSource:     model.NewNullVideoSource(model.VideoSourceBluRay),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "POV.S35E01.720p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        900000000,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeTvShow),
					BaseTitle:       model.NewNullString("POV"),
					Episodes:        model.Episodes{}.AddEpisode(35, 1),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV720p),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Hardcore.Pawn.4x05.720p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        700000000,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeTvShow),
					BaseTitle:       model.NewNullString("Hardcore Pawn"),
					Episodes:        model.Episodes{}.AddEpisode(4, 5),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV720p),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Brazzers.XXX.S01E01.1080p.mp4",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mp4"),
				Size:        1500000000,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeXxx),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Hot.Sex.Tape.2022.1080p.mp4",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mp4"),
				Size:        1200000000,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeXxx),
					BaseTitle:       model.NewNullString("Hot Sex Tape"),
					Date:            model.Date{Year: 2022},
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Dune.Part.Two.2024.1080p.BluRay.x265",
				FilesStatus: model.FilesStatusNoInfo,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeMovie),
					BaseTitle:       model.NewNullString("Dune Part Two"),
					Date:            model.Date{Year: 2024},
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
					VideoSource:     model.NewNullVideoSource(model.VideoSourceBluRay),
					VideoCodec:      model.NewNullVideoCodec(model.VideoCodecX265),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Breaking.Bad.S01E01.1080p.BluRay",
				FilesStatus: model.FilesStatusNoInfo,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeTvShow),
					BaseTitle:       model.NewNullString("Breaking Bad"),
					Episodes:        model.Episodes{}.AddEpisode(1, 1),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
					VideoSource:     model.NewNullVideoSource(model.VideoSourceBluRay),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "[SubsPlease] Sousou no Frieren - 01 (1080p)",
				FilesStatus: model.FilesStatusNoInfo,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeTvShow),
					BaseTitle:       model.NewNullString("Sousou no Frieren"),
					Episodes:        model.Episodes{}.AddEpisode(1, 1),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Pink.Floyd.Discography.FLAC",
				FilesStatus: model.FilesStatusNoInfo,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType: model.NewNullContentType(model.ContentTypeMusic),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Random.Archive.Backup",
				FilesStatus: model.FilesStatusNoInfo,
			},
			flags: Flags{
				flagAPIsEnabled:        false,
				flagLocalSearchEnabled: false,
			},
			expected: classification.Result{},
		},
		{
			torrent: model.Torrent{
				Name:        "Localized.Movie.2020.1080p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1000000000,
			},
			tmdbLanguage: "fr-FR",
			prepareMocks: func(mocks testClassifierMocks) {
				lang := model.NewNullString("fr-FR")

				mocks.search.On(
					"ContentBySearch",
					matchContext,
					model.ContentTypeMovie,
					"Localized Movie",
					model.Year(2020),
				).Return(model.Content{}, classification.ErrUnmatched)
				mocks.tmdbClient.On(
					"SearchMovie",
					matchContext,
					tmdb.SearchMovieRequest{
						Query:        "Localized Movie",
						Year:         2020,
						IncludeAdult: true,
						Language:     lang,
					},
				).Return(tmdb.SearchMovieResponse{
					Results: []tmdb.SearchMovieResult{
						{
							ID:            777,
							Title:         localizedTitle,
							OriginalTitle: localizedTitle,
						},
					},
				}, nil)
				mocks.tmdbClient.On(
					"MovieAlternativeTitles",
					matchContext,
					tmdb.MovieAlternativeTitlesRequest{ID: 777},
				).Return(tmdb.MovieAlternativeTitlesResponse{
					ID: 777,
					Titles: []tmdb.AlternativeTitle{
						{ISO31661: "US", Title: "Localized Movie"},
					},
				}, nil)
				mocks.tmdbClient.On(
					"MovieDetails",
					matchContext,
					tmdb.MovieDetailsRequest{
						ID:       777,
						Language: lang,
					},
				).Return(tmdb.MovieDetailsResponse{
					ID:            777,
					Title:         localizedTitle,
					OriginalTitle: localizedTitle,
					ReleaseDate:   "2020-05-01",
				}, nil)
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeMovie),
					BaseTitle:       model.NewNullString("Localized Movie"),
					Date:            model.Date{Year: 2020},
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
				},
				Content: &model.Content{
					Type:          model.ContentTypeMovie,
					Source:        "tmdb",
					ID:            "777",
					Title:         localizedTitle,
					ReleaseDate:   model.Date{Year: 2020, Month: 5, Day: 1},
					ReleaseYear:   2020,
					Adult:         model.NewNullBool(false),
					OriginalTitle: model.NewNullString(localizedTitle),
					Popularity:    model.NewNullFloat32(0),
					VoteAverage:   model.NewNullFloat32(0),
					VoteCount:     model.NewNullUint(0),
				},
			},
		},
		{
			torrent: model.Torrent{
				Name:        "Frieren.Beyond.Journeys.End.S01E01.1080p.mkv",
				FilesStatus: model.FilesStatusSingle,
				Extension:   model.NewNullString("mkv"),
				Size:        1000000000,
			},
			prepareMocks: func(mocks testClassifierMocks) {
				mocks.search.On(
					"ContentBySearch",
					matchContext,
					model.ContentTypeTvShow,
					"Frieren Beyond Journeys End",
					model.Year(0),
				).Return(model.Content{}, classification.ErrUnmatched)
				mocks.tmdbClient.On(
					"SearchTv",
					matchContext,
					tmdb.SearchTvRequest{
						Query:        "Frieren Beyond Journeys End",
						IncludeAdult: true,
					},
				).Return(tmdb.SearchTvResponse{
					Results: []tmdb.SearchTvResult{
						{
							ID:           209867,
							Name:         frierenTitle,
							OriginalName: frierenOriginalTitle,
						},
					},
				}, nil)
				mocks.tmdbClient.On(
					"TvAlternativeTitles",
					matchContext,
					tmdb.TvAlternativeTitlesRequest{SeriesID: 209867},
				).Return(tmdb.TvAlternativeTitlesResponse{
					ID: 209867,
					Results: []tmdb.AlternativeTitle{
						{ISO31661: "US", Title: "Frieren: Beyond Journey's End"},
					},
				}, nil)
				mocks.tmdbClient.On(
					"TvDetails",
					matchContext,
					tmdb.TvDetailsRequest{
						SeriesID:         209867,
						AppendToResponse: []string{"external_ids"},
					},
				).Return(tmdb.TvDetailsResponse{
					ID:           209867,
					Name:         frierenTitle,
					OriginalName: frierenOriginalTitle,
					FirstAirDate: "2023-09-29",
				}, nil)
			},
			expected: classification.Result{
				ContentAttributes: classification.ContentAttributes{
					ContentType:     model.NewNullContentType(model.ContentTypeTvShow),
					BaseTitle:       model.NewNullString("Frieren Beyond Journeys End"),
					Episodes:        model.Episodes{}.AddEpisode(1, 1),
					VideoResolution: model.NewNullVideoResolution(model.VideoResolutionV1080p),
				},
				Content: &model.Content{
					Type:          model.ContentTypeTvShow,
					Source:        "tmdb",
					ID:            "209867",
					Title:         frierenTitle,
					ReleaseDate:   model.Date{Year: 2023, Month: 9, Day: 29},
					ReleaseYear:   2023,
					OriginalTitle: model.NewNullString(frierenOriginalTitle),
					Popularity:    model.NewNullFloat32(0),
					VoteAverage:   model.NewNullFloat32(0),
					VoteCount:     model.NewNullUint(0),
					Collections:   []model.ContentCollection{},
				},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(fmt.Sprintf("torrent: %s", tc.torrent.Name), func(t *testing.T) {
			t.Parallel()

			mocks := newTestClassifierMocks(t, tc.tmdbLanguage)

			source, sourceErr := yamlSourceProvider{rawSourceProvider: coreSourceProvider{}}.source()
			if sourceErr != nil {
				t.Fatal(sourceErr)
				return
			}

			workflow, compileErr := mocks.compiler.Compile(source)
			if compileErr != nil {
				t.Fatal(compileErr)
				return
			}

			if tc.prepareMocks != nil {
				tc.prepareMocks(mocks)
			}

			result, runErr := workflow.Run(context.Background(), "default", tc.flags, tc.torrent)
			if runErr != nil {
				assert.Equal(t, tc.expectedErr, runErr)
				t.Log(runErr)
			} else {
				assert.Equal(t, tc.expected, result)
			}
		})
	}
}

type testClassifierMocks struct {
	compiler   Compiler
	search     *classifier_mocks.LocalSearch
	tmdbClient *tmdb_mocks.Client
}

func newTestClassifierMocks(t *testing.T, tmdbLang string) testClassifierMocks {
	t.Helper()

	search := classifier_mocks.NewLocalSearch(t)
	tmdbClient := tmdb_mocks.NewClient(t)

	var lang model.NullString
	if tmdbLang != "" {
		lang = model.NewNullString(tmdbLang)
	}

	return testClassifierMocks{
		compiler: compiler{
			options: []compilerOption{
				compilerFeatures(defaultFeatures),
				celEnvOption,
			},
			dependencies: dependencies{
				search:       search,
				tmdbClient:   tmdbClient,
				tmdbLanguage: lang,
			},
		},
		search:     search,
		tmdbClient: tmdbClient,
	}
}
