package torznab

import (
	"reflect"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configresolver"
	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigResolutionWithExtendedProfileFields(t *testing.T) {
	t.Parallel()

	resolver := configresolver.NewMap(map[string]any{
		"torznab": map[string]any{
			"profiles": []any{
				map[string]any{
					"id":                    "clean",
					"tags":                  []any{"armiger-lang-english", "armiger-eng-subs"},
					"required_tags":         []any{"armiger-viability-alive-viable"},
					"excluded_tags":         []any{"armiger-mondrian-failed", "armiger-dub-raw-or-vernacular"},
					"min_seeders":           1,
					"fallback_title_search": true,
					"include_tags":          true,
				},
			},
		},
	}, validator.New())

	resolved, ok, err := resolver.Resolve([]string{"torznab", "profiles"}, reflect.TypeFor[[]Profile]())
	require.NoError(t, err)
	require.True(t, ok)

	items, ok := resolved.([]any)
	require.True(t, ok)
	require.Len(t, items, 1)

	rawProfile, ok := items[0].(Profile)
	require.True(t, ok)

	cfg := Config{Profiles: []Profile{rawProfile}}.MergeDefaults()

	profile, ok := cfg.GetProfile("clean")
	require.True(t, ok)
	assert.Equal(t, []string{"armiger-lang-english", "armiger-eng-subs"}, profile.Tags)
	assert.Equal(t, []string{"armiger-viability-alive-viable"}, profile.RequiredTags)
	assert.Equal(t, []string{"armiger-mondrian-failed", "armiger-dub-raw-or-vernacular"}, profile.ExcludedTags)
	require.NotNil(t, profile.MinSeeders)
	assert.Equal(t, uint(1), *profile.MinSeeders)
	assert.True(t, profile.FallbackTitleSearch)
	assert.True(t, profile.IncludeTags)
}
