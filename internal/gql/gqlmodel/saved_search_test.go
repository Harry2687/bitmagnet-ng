package gqlmodel

import (
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSavedSearchGQLMapping(t *testing.T) {
	t.Parallel()

	qs := "ubuntu"
	scope := gen.TorrentContentSearchScopeName
	partial := true
	ct := "software"
	minSize := 1024
	minSeeders := 5
	preset := "7d"
	desc := true

	input := gen.SavedSearchParamsInput{
		QueryString:  graphql.OmittableOf(&qs),
		SearchScope:  graphql.OmittableOf(&scope),
		PartialMatch: graphql.OmittableOf(&partial),
		ContentType:  graphql.OmittableOf(&ct),
		SizeRange: graphql.OmittableOf(&gen.IntRangeInput{
			Min: graphql.OmittableOf(&minSize),
		}),
		SeedersRange: graphql.OmittableOf(&gen.IntRangeInput{
			Min: graphql.OmittableOf(&minSeeders),
		}),
		PublishedRange: graphql.OmittableOf(&gen.SavedSearchPublishedRangeInput{
			Preset: graphql.OmittableOf(&preset),
		}),
		Facets: graphql.OmittableOf(&gen.SavedSearchFacetsInput{
			TorrentTag:      graphql.OmittableOf([]string{"linux"}),
			VideoResolution: graphql.OmittableOf([]string{"V2160p", "null"}),
		}),
		OrderBy: graphql.OmittableOf(&gen.TorrentContentOrderByInput{
			Field:      gen.TorrentContentOrderByFieldSeeders,
			Descending: graphql.OmittableOf(&desc),
		}),
	}

	params, err := fromGQLSavedSearchParamsInput(input)
	require.NoError(t, err)
	assert.Equal(t, "ubuntu", params.QueryString)
	assert.Equal(t, "name", params.SearchScope)
	assert.True(t, params.PartialMatch)
	require.NotNil(t, params.ContentType)
	assert.Equal(t, "software", *params.ContentType)
	require.NotNil(t, params.SizeRange)
	require.NotNil(t, params.SizeRange.Min)
	assert.Equal(t, uint(1024), *params.SizeRange.Min)
	require.NotNil(t, params.PublishedRange)
	assert.Equal(t, "7d", params.PublishedRange.Preset)
	assert.Equal(t, []string{"linux"}, params.Facets.TorrentTag)
	assert.Equal(t, []string{"V2160p", "null"}, params.Facets.VideoResolution)

	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	out := toGQLSavedSearch(savedsearch.SavedSearch{
		ID:          "1",
		Name:        "Ubuntu ISOs",
		Slug:        "ubuntu-isos",
		QueryParams: params,
		FeedEnabled: true,
		FeedLimit:   50,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	assert.Equal(t, "Ubuntu ISOs", out.Name)
	assert.Equal(t, "ubuntu-isos", out.Slug)
	require.NotNil(t, out.QueryParams.QueryString)
	assert.Equal(t, "ubuntu", *out.QueryParams.QueryString)
	require.NotNil(t, out.QueryParams.SearchScope)
	assert.Equal(t, gen.TorrentContentSearchScopeName, *out.QueryParams.SearchScope)
	require.NotNil(t, out.QueryParams.OrderBy)
	assert.Equal(t, gen.TorrentContentOrderByFieldSeeders, out.QueryParams.OrderBy.Field)
	assert.True(t, out.QueryParams.OrderBy.Descending)
}
