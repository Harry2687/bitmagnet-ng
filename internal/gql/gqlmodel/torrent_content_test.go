package gqlmodel

import (
	"testing"

	"github.com/99designs/gqlgen/graphql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func intPtr(v int) *int {
	return &v
}

func TestParseUintRangeInput(t *testing.T) {
	t.Parallel()

	t.Run("valid min and max", func(t *testing.T) {
		t.Parallel()

		minVal, maxVal, err := parseUintRangeInput(gen.IntRangeInput{
			Min: graphql.OmittableOf(intPtr(0)),
			Max: graphql.OmittableOf(intPtr(500)),
		})
		require.NoError(t, err)
		require.NotNil(t, minVal)
		require.NotNil(t, maxVal)
		assert.Equal(t, uint(0), *minVal)
		assert.Equal(t, uint(500), *maxVal)
	})

	t.Run("empty bounds", func(t *testing.T) {
		t.Parallel()

		minVal, maxVal, err := parseUintRangeInput(gen.IntRangeInput{})
		require.NoError(t, err)
		assert.Nil(t, minVal)
		assert.Nil(t, maxVal)
	})

	t.Run("rejects negative bounds", func(t *testing.T) {
		t.Parallel()

		_, _, err := parseUintRangeInput(gen.IntRangeInput{
			Min: graphql.OmittableOf(intPtr(-1)),
		})
		require.ErrorIs(t, err, errNegativeRangeBound)

		_, _, err = parseUintRangeInput(gen.IntRangeInput{
			Max: graphql.OmittableOf(intPtr(-10)),
		})
		require.ErrorIs(t, err, errNegativeRangeBound)
	})
}

func TestSearchScopeHelpers(t *testing.T) {
	t.Parallel()

	nameScope := gen.TorrentContentSearchScopeName
	filesScope := gen.TorrentContentSearchScopeFiles
	allScope := gen.TorrentContentSearchScopeAll

	assert.Equal(
		t,
		gen.TorrentContentSearchScopeAll,
		resolveSearchScope(graphql.Omittable[*gen.TorrentContentSearchScope]{}),
	)
	assert.Equal(t, gen.TorrentContentSearchScopeName, resolveSearchScope(graphql.OmittableOf(&nameScope)))
	assert.Equal(t, gen.TorrentContentSearchScopeFiles, resolveSearchScope(graphql.OmittableOf(&filesScope)))

	assert.Empty(t, searchScopeWeight(allScope))
	assert.Equal(t, "A", searchScopeWeight(nameScope))
	assert.Equal(t, "D", searchScopeWeight(filesScope))

	trueVal := true

	assert.False(t, resolveBoolOption(graphql.Omittable[*bool]{}))
	assert.True(t, resolveBoolOption(graphql.OmittableOf(&trueVal)))
}
