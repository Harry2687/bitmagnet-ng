package adapter

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchRequestEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("rejects unknown Torznab function with error code 202", func(t *testing.T) {
		t.Parallel()

		_, err := searchRequestToQueryOptions(torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    "audio",
		})
		require.Error(t, err)

		var torznabErr torznab.Error

		require.ErrorAs(t, err, &torznabErr)
		assert.Equal(t, 202, torznabErr.Code)
	})

	t.Run("clamps limit to profile MaxLimit and applies DisableOrderByRelevance", func(t *testing.T) {
		t.Parallel()

		profile := torznab.Profile{
			ID:                      "custom",
			DisableOrderByRelevance: true,
			DefaultLimit:            20,
			MaxLimit:                50,
			Tags:                    []string{"verified"},
		}.MergeDefaults()

		sqlStr, args := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: profile,
			Type:    torznab.FunctionSearch,
			Query:   "ubuntu",
			Limit:   model.NewNullUint(500),
			Offset:  model.NewNullUint(10),
		})

		assert.NotContains(t, sqlStr, "ts_rank_cd(")
		assert.Contains(t, sqlStr, `"torrent_contents"."published_at" AS _order_0`)
		assert.Contains(t, sqlStr, `ORDER BY "_order_0" DESC`)
		assert.Contains(t, sqlStr, "LIMIT $")
		assert.Contains(t, sqlStr, "OFFSET $")
		assert.Contains(t, args, 50)
		assert.Contains(t, args, 10)
		assert.Contains(t, sqlStr, "torrent_tags")
	})

	t.Run("maps resolution, 3D, audio, PC, and comic categories", func(t *testing.T) {
		t.Parallel()

		sqlStr, args := captureTorznabSearchSQL(t, torznab.SearchRequest{
			Profile: torznab.ProfileDefault,
			Type:    torznab.FunctionSearch,
			Cats: []int{
				torznab.CategoryMoviesUHD.ID,
				torznab.CategoryMovies3D.ID,
				torznab.CategoryTVSD.ID,
				torznab.CategoryXXX.ID,
				torznab.CategoryPC.ID,
				torznab.CategoryAudioAudiobook.ID,
				torznab.CategoryBooksComics.ID,
			},
		})

		assert.Contains(t, sqlStr, " OR ")
		assert.Contains(t, args, model.VideoResolutionV2160p)
		assert.Contains(t, args, model.Video3DV3D)
		assert.Contains(t, args, model.VideoResolutionV480p)
		assert.Contains(t, args, "xxx")
		assert.Contains(t, args, "software")
		assert.Contains(t, args, "game")
		assert.Contains(t, args, "audiobook")
		assert.Contains(t, args, "comic")
	})
}
