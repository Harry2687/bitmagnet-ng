package gqlmodel

import (
	"math"
	"testing"

	q "github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
)

func TestClampSearchParams(t *testing.T) {
	t.Parallel()

	t.Run("clamps zero and oversized limits", func(t *testing.T) {
		t.Parallel()

		zero := clampSearchParams(q.SearchParams{Limit: model.NewNullUint(0)})
		assert.Equal(t, uint(1), zero.Limit.Uint)

		oversized := clampSearchParams(q.SearchParams{Limit: model.NewNullUint(10_000)})
		assert.Equal(t, maxSearchLimit, oversized.Limit.Uint)
	})

	t.Run("clamps oversized offset and page overflow", func(t *testing.T) {
		t.Parallel()

		got := clampSearchParams(q.SearchParams{
			Limit:  model.NewNullUint(50),
			Offset: model.NewNullUint(500_000),
			Page:   model.NewNullUint(math.MaxUint),
		})
		assert.Equal(t, uint(50), got.Limit.Uint)
		assert.Equal(t, maxSearchOffset, got.Offset.Uint)
		assert.Equal(t, (maxSearchOffset/50)+1, got.Page.Uint)
	})

	t.Run("clamps page when limit is invalid", func(t *testing.T) {
		t.Parallel()

		got := clampSearchParams(q.SearchParams{
			Page: model.NewNullUint(999_999),
		})
		assert.Equal(t, maxSearchOffset+1, got.Page.Uint)
	})
}
