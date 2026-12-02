package savedsearch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeAndValidateSlug(t *testing.T) {
	t.Parallel()

	t.Run("normalizes arbitrary names into clean slugs", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "4k-sci-fi-movies", NormalizeSlug("  4K Sci-Fi Movies!! "))
		assert.Equal(t, "ubuntu-isos-2026", NormalizeSlug("Ubuntu_ISOs___2026"))
		assert.Empty(t, NormalizeSlug("!!!"))
	})

	t.Run("validates slugs strictly", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, ValidateSlug("my-feed-1"))
		require.NoError(t, ValidateSlug("a"))
		require.ErrorIs(t, ValidateSlug(""), ErrInvalidInput)
		require.ErrorIs(t, ValidateSlug("Upper-Case"), ErrInvalidInput)
		require.ErrorIs(t, ValidateSlug("double--hyphen"), ErrInvalidInput)
		require.ErrorIs(t, ValidateSlug("-leading"), ErrInvalidInput)
		require.ErrorIs(t, ValidateSlug("trailing-"), ErrInvalidInput)
		require.ErrorIs(t, ValidateSlug("has space"), ErrInvalidInput)
	})
}

func TestParamsEncodingAndSearchOptions(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	t.Run("round-trips params and resolves dynamic published presets", func(t *testing.T) {
		t.Parallel()

		ct := "movie"
		minSize := uint(1024 * 1024 * 1024)
		minSeeders := uint(10)

		p := Params{
			QueryString:  "  dune  ",
			SearchScope:  "name",
			PartialMatch: true,
			ContentType:  &ct,
			SizeRange:    &NumericRange{Min: &minSize},
			SeedersRange: &NumericRange{Min: &minSeeders},
			PublishedRange: &PublishedRange{
				Preset: "7d",
			},
			Facets: Facets{
				VideoResolution: []string{"V2160p"},
				TorrentTag:      []string{"4k"},
			},
			OrderBy: &OrderBy{
				Field:      "seeders",
				Descending: true,
			},
		}

		raw, err := EncodeParams(p)
		require.NoError(t, err)

		decoded, err := ParseParams(raw)
		require.NoError(t, err)
		assert.Equal(t, "dune", decoded.QueryString)
		assert.Equal(t, "name", decoded.SearchScope)
		assert.True(t, decoded.PartialMatch)
		require.NotNil(t, decoded.ContentType)
		assert.Equal(t, "movie", *decoded.ContentType)

		from, to, err := ResolvePublishedAtRange(decoded.PublishedRange, now)
		require.NoError(t, err)
		require.NotNil(t, from)
		assert.Nil(t, to)
		assert.Equal(t, now.Add(-7*24*time.Hour), *from)

		opts, err := BuildSearchOptions(decoded, 25, now)
		require.NoError(t, err)
		assert.NotEmpty(t, opts)
	})

	t.Run("resolves absolute ISO date bounds", func(t *testing.T) {
		t.Parallel()

		from, to, err := ResolvePublishedAtRange(&PublishedRange{
			From: "2026-01-10",
			To:   "2026-01-20",
		}, now)
		require.NoError(t, err)
		require.NotNil(t, from)
		require.NotNil(t, to)
		assert.Equal(t, time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC), *from)
		assert.Equal(t, time.Date(2026, 1, 20, 23, 59, 59, 999_000_000, time.UTC), *to)
	})

	t.Run("rejects invalid search scope, preset, and orderBy", func(t *testing.T) {
		t.Parallel()

		_, err := EncodeParams(Params{SearchScope: "invalid"})
		require.ErrorIs(t, err, ErrInvalidInput)

		_, err = EncodeParams(Params{PublishedRange: &PublishedRange{Preset: "99d"}})
		require.ErrorIs(t, err, ErrInvalidInput)

		_, err = EncodeParams(Params{OrderBy: &OrderBy{Field: "bogus"}})
		require.ErrorIs(t, err, ErrInvalidInput)
	})
}
