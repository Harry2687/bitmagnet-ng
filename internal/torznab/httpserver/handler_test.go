package httpserver_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
	torznabhttp "github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab/httpserver"
	torznab_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab/mocks"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var testCfg = torznab.Config{
	Profiles: []torznab.Profile{
		{
			ID:           "test",
			Title:        "Test",
			DefaultLimit: 1000,
			MaxLimit:     2000,
			Tags:         []string{"test"},
		},
	},
}.MergeDefaults()

type testHarness struct {
	t                *testing.T
	clientMock       *torznab_mocks.Client
	responseRecorder *httptest.ResponseRecorder
	engine           *gin.Engine
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()

	return newTestHarnessWithConfig(t, testCfg, httpserver.NewDefaultConfig())
}

func newTestHarnessWithConfig(t *testing.T, cfg torznab.Config, httpCfg httpserver.Config) *testHarness {
	t.Helper()

	clientMock := torznab_mocks.NewClient(t)
	lazyClient := lazy.New[torznab.Client](func() (torznab.Client, error) {
		return clientMock, nil
	})

	engine := gin.New()
	err := torznabhttp.New(lazyClient, cfg, httpCfg).Apply(engine)

	require.NoError(t, err)

	return &testHarness{
		t:                t,
		clientMock:       clientMock,
		responseRecorder: httptest.NewRecorder(),
		engine:           engine,
	}
}

func TestCaps(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		url     string
		profile torznab.Profile
	}{
		{
			url:     "/torznab/?t=caps",
			profile: torznab.ProfileDefault,
		},
		{
			url:     "/torznab/api?t=caps",
			profile: torznab.ProfileDefault,
		},
		{
			url:     "/torznab/test?t=caps",
			profile: testCfg.Profiles[0],
		},
		{
			url:     "/torznab/test/api?t=caps",
			profile: testCfg.Profiles[0],
		},
		{
			url:     "/torznab/test/api/?t=caps",
			profile: testCfg.Profiles[0],
		},
	} {
		t.Run(testCase.url, func(t *testing.T) {
			t.Parallel()

			h := newTestHarness(t)

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, testCase.url, nil)
			require.NoError(t, err)

			h.engine.ServeHTTP(h.responseRecorder, req)

			assert.Equal(t, http.StatusOK, h.responseRecorder.Code)
			assert.Equal(
				t,
				"application/xml; charset=utf-8",
				h.responseRecorder.Header().Get("Content-Type"),
			)

			expectedXML, err := testCase.profile.Caps().XML()
			require.NoError(t, err)
			assert.Equal(t, string(expectedXML), h.responseRecorder.Body.String())
		})
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		url             string
		expectedRequest torznab.SearchRequest
	}{
		{
			url: fmt.Sprintf("/torznab/?%s", url.Values{
				torznab.ParamType: []string{torznab.FunctionSearch},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionSearch,
			},
		},
		{
			url: fmt.Sprintf("/torznab/?%s", url.Values{
				torznab.ParamType: []string{torznab.FunctionMovie},
				torznab.ParamCat: []string{
					strings.Join([]string{"2000", "2030"}, ","),
				},
				torznab.ParamLimit:  []string{"10"},
				torznab.ParamOffset: []string{"100"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionMovie,
				Cats:    []int{2000, 2030},
				Limit:   model.NewNullUint(10),
				Offset:  model.NewNullUint(100),
			},
		},
		{
			url: fmt.Sprintf("/torznab/%s?%s", testCfg.Profiles[0].ID, url.Values{
				torznab.ParamType: []string{torznab.FunctionSearch},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: testCfg.Profiles[0],
				Type:    torznab.FunctionSearch,
			},
		},
		{
			url: fmt.Sprintf("/torznab/%s?%s", torznab.ProfileDefault.ID, url.Values{
				torznab.ParamType:   []string{torznab.FunctionTV},
				torznab.ParamIMDBID: []string{"123"},
				torznab.ParamSeason: []string{"1"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionTV,
				IMDBID:  model.NewNullString("123"),
				Season:  model.NewNullInt(1),
			},
		},
		{
			url: fmt.Sprintf("/torznab/%s?%s", torznab.ProfileDefault.ID, url.Values{
				torznab.ParamType:    []string{torznab.FunctionTV},
				torznab.ParamTMDBID:  []string{"123"},
				torznab.ParamSeason:  []string{"2"},
				torznab.ParamEpisode: []string{"3"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionTV,
				TMDBID:  model.NewNullString("123"),
				Season:  model.NewNullInt(2),
				Episode: model.NewNullInt(3),
			},
		},
		{
			url: fmt.Sprintf("/torznab/%s?%s", torznab.ProfileDefault.ID, url.Values{
				torznab.ParamType:   []string{torznab.FunctionSearch},
				torznab.ParamOffset: []string{"-5"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionSearch,
			},
		},
		{
			url: fmt.Sprintf("/torznab/%s?%s", torznab.ProfileDefault.ID, url.Values{
				torznab.ParamType:   []string{torznab.FunctionSearch},
				torznab.ParamOffset: []string{"99999"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionSearch,
				Offset:  model.NewNullUint(10_000),
			},
		},
		{
			url: fmt.Sprintf("/torznab/api?%s", url.Values{
				torznab.ParamType:   []string{torznab.FunctionTV},
				torznab.ParamTVDBID: []string{"81189"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionTV,
				TVDBID:  model.NewNullString("81189"),
			},
		},
		{
			url: fmt.Sprintf("/torznab/api?%s", url.Values{
				torznab.ParamType:    []string{torznab.FunctionTV},
				torznab.ParamSeason:  []string{"2024"},
				torznab.ParamEpisode: []string{"01/15"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile:     torznab.ProfileDefault,
				Type:        torznab.FunctionTV,
				EpisodeDate: model.Date{Year: 2024, Month: 1, Day: 15},
			},
		},
		{
			url: fmt.Sprintf("/torznab/api?%s", url.Values{
				torznab.ParamType:    []string{torznab.FunctionTV},
				torznab.ParamSeason:  []string{"2024"},
				torznab.ParamEpisode: []string{"1-5"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile:     torznab.ProfileDefault,
				Type:        torznab.FunctionTV,
				EpisodeDate: model.Date{Year: 2024, Month: 1, Day: 5},
			},
		},
		{
			url: fmt.Sprintf("/torznab/api?%s", url.Values{
				torznab.ParamType:    []string{torznab.FunctionTV},
				torznab.ParamSeason:  []string{"2024"},
				torznab.ParamEpisode: []string{"02/30"},
			}.Encode()),
			expectedRequest: torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionTV,
				Season:  model.NewNullInt(2024),
			},
		},
	} {
		t.Run(testCase.url, func(t *testing.T) {
			t.Parallel()

			h := newTestHarness(t)

			result := torznab.SearchResult{}
			h.clientMock.EXPECT().Search(
				mock.Anything,
				testCase.expectedRequest,
			).Return(result, nil).Times(1)

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, testCase.url, nil)
			require.NoError(t, err)

			h.engine.ServeHTTP(h.responseRecorder, req)

			assert.Equal(t, http.StatusOK, h.responseRecorder.Code)

			resultXML, err := result.XML()
			require.NoError(t, err)
			assert.Equal(t, string(resultXML), h.responseRecorder.Body.String())
		})
	}
}

func TestBaseURLAndDefaultProfileOverride(t *testing.T) {
	t.Parallel()

	t.Run("derives BaseURL from Host, X-Forwarded-Proto, and http_server.base_path", func(t *testing.T) {
		t.Parallel()

		httpCfg := httpserver.NewDefaultConfig()
		httpCfg.BasePath = "/bitmagnet"

		h := newTestHarnessWithConfig(t, testCfg, httpCfg)
		h.clientMock.EXPECT().Search(
			mock.Anything,
			torznab.SearchRequest{
				Profile: torznab.ProfileDefault,
				Type:    torznab.FunctionSearch,
				BaseURL: "https://search.example.com/bitmagnet",
			},
		).Return(torznab.SearchResult{}, nil).Times(1)

		req, err := http.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/torznab/api?t=search",
			nil,
		)
		require.NoError(t, err)

		req.Host = "search.example.com"
		req.Header.Set("X-Forwarded-Proto", "https")

		h.engine.ServeHTTP(h.responseRecorder, req)
		assert.Equal(t, http.StatusOK, h.responseRecorder.Code)
	})

	t.Run("prefers ExternalURL and allows overriding default profile", func(t *testing.T) {
		t.Parallel()

		customDefault := torznab.Profile{
			ID:         "default",
			Title:      "Custom Default",
			PacksFirst: false,
		}.MergeDefaults()
		cfg := torznab.Config{
			ExternalURL: "https://torznab.example.org/bm/",
			Profiles:    []torznab.Profile{customDefault},
		}.MergeDefaults()

		h := newTestHarnessWithConfig(t, cfg, httpserver.NewDefaultConfig())
		h.clientMock.EXPECT().Search(
			mock.Anything,
			torznab.SearchRequest{
				Profile: customDefault,
				Type:    torznab.FunctionSearch,
				BaseURL: "https://torznab.example.org/bm",
			},
		).Return(torznab.SearchResult{}, nil).Times(1)

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/torznab/?t=search", nil)
		require.NoError(t, err)

		req.Host = "ignored.internal"

		h.engine.ServeHTTP(h.responseRecorder, req)
		assert.Equal(t, http.StatusOK, h.responseRecorder.Code)
	})

	t.Run("returns code attribute on Torznab error XML", func(t *testing.T) {
		t.Parallel()

		h := newTestHarness(t)

		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "/torznab/api", nil)
		require.NoError(t, err)

		h.engine.ServeHTTP(h.responseRecorder, req)
		assert.Equal(t, http.StatusOK, h.responseRecorder.Code)
		assert.Contains(t, h.responseRecorder.Body.String(), `<error code="200"`)
	})
}
