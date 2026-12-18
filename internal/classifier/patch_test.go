package classifier

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyPatch(t *testing.T) {
	t.Parallel()

	t.Run("respects overwrite flags for existing values", func(t *testing.T) {
		t.Parallel()

		base := classification.Result{
			ContentAttributes: classification.ContentAttributes{
				ContentType: model.NewNullContentType(model.ContentTypeMovie),
				BaseTitle:   model.NewNullString("Original Title"),
				Date:        model.Date{Year: 2020},
			},
			Tags: map[string]struct{}{"keep-me": {}},
		}

		newCT := "tv_show"
		newTitle := "Updated Title"
		newYear := uint16(2024)
		episodes := "S01E02"

		res, err := applyPatch(base, ClassificationPatch{
			ContentType: &newCT,
			BaseTitle:   &newTitle,
			Year:        &newYear,
			Episodes:    &episodes,
			AddTags:     []string{"new-tag"},
		}, PatchOptions{
			OverwriteContentType: true,
			OverwriteBaseTitle:   false,
			OverwriteYear:        false,
			OverwriteEpisodes:    false,
		})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), res.ContentType)
		assert.Equal(t, model.NewNullString("Original Title"), res.BaseTitle)
		assert.Equal(t, model.Year(2020), res.Date.Year)
		assert.Equal(t, model.Episodes{}.AddEpisode(1, 2), res.Episodes)
		assert.Contains(t, res.Tags, "keep-me")
		assert.Contains(t, res.Tags, "new-tag")
	})

	t.Run("rejects below min_confidence", func(t *testing.T) {
		t.Parallel()

		ct := "movie"
		conf := 0.45

		_, err := applyPatch(classification.Result{}, ClassificationPatch{
			ContentType: &ct,
			Confidence:  &conf,
		}, PatchOptions{
			MinConfidence: 0.7,
		})
		require.ErrorIs(t, err, classification.ErrUnmatched)
	})

	t.Run("strict validation errors on invalid fields while lenient skips", func(t *testing.T) {
		t.Parallel()

		badCT := "not_a_type"
		_, err := applyPatch(classification.Result{}, ClassificationPatch{
			ContentType: &badCT,
		}, PatchOptions{
			StrictValidation: true,
			ErrorContext:     "webhook",
		})
		require.ErrorContains(t, err, "invalid webhook content_type")

		res, err := applyPatch(classification.Result{}, ClassificationPatch{
			ContentType: &badCT,
			AddTags:     []string{"valid-tag", "INVALID TAG"},
		}, PatchOptions{
			StrictValidation: false,
		})
		require.NoError(t, err)
		assert.False(t, res.ContentType.Valid)
		assert.Contains(t, res.Tags, "valid-tag")
		assert.NotContains(t, res.Tags, "INVALID TAG")
	})

	t.Run("removes tags by prefix and explicit list before adding replacements", func(t *testing.T) {
		t.Parallel()

		base := classification.Result{
			Tags: map[string]struct{}{
				"armiger-viability-dead":     {},
				"armiger-movie":              {},
				"custom-manual-keep":         {},
				"explicit-remove-then-readd": {},
				"explicit-remove-only":       {},
				"armiger-mondrian-failed":    {},
			},
		}

		res, err := applyPatch(base, ClassificationPatch{
			RemoveTagPrefixes: []string{" Armiger- "},
			AddTags:           []string{"armiger-viability-alive-viable", "explicit-remove-then-readd"},
			RemoveTags:        []string{"explicit-remove-only"},
		}, PatchOptions{})
		require.NoError(t, err)
		assert.Contains(t, res.Tags, "custom-manual-keep")
		assert.Contains(t, res.Tags, "armiger-viability-alive-viable")
		assert.Contains(t, res.Tags, "explicit-remove-then-readd")
		assert.NotContains(t, res.Tags, "armiger-viability-dead")
		assert.NotContains(t, res.Tags, "armiger-mondrian-failed")
		assert.NotContains(t, res.Tags, "explicit-remove-only")
		assert.Contains(t, res.RemoveTagPrefixes, "armiger-")
		assert.Contains(t, res.RemoveTags, "explicit-remove-only")
		assert.NotContains(t, res.RemoveTags, "explicit-remove-then-readd")
	})
}
