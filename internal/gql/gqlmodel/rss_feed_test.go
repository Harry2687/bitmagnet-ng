package gqlmodel

import (
	"context"
	"net/http"
	"testing"

	"github.com/99designs/gqlgen/graphql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/rss"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRssFeedGQLModelMasksHeaders(t *testing.T) {
	t.Parallel()

	svc := rss.NewService(rss.NewDefaultConfig(), rss.NewMemoryStore(), nil, &http.Client{}, nil)
	ctx := context.Background()

	mut := RssFeedMutation{RssFeed: svc}
	qry := RssFeedQuery{RssFeed: svc}

	headers := []gen.RssFeedHeaderInput{
		{Key: "Authorization", Value: "Bearer super-secret"},
	}

	created, err := mut.Create(ctx, gen.RssFeedCreateInput{
		Name:    "Private Feed",
		URL:     "https://tracker.example.com/rss",
		Headers: graphql.OmittableOf(headers),
	})
	require.NoError(t, err)
	assert.True(t, created.HasHeaders)
	assert.Equal(t, []string{"Authorization"}, created.HeaderKeys)

	listRes, err := qry.List(ctx)
	require.NoError(t, err)
	require.Len(t, listRes.Items, 1)
	assert.Equal(t, created.ID, listRes.Items[0].ID)

	clearVal := true
	updated, err := mut.Update(ctx, gen.RssFeedUpdateInput{
		ID:           created.ID,
		ClearHeaders: graphql.OmittableOf(&clearVal),
	})
	require.NoError(t, err)
	assert.False(t, updated.HasHeaders)
	assert.Empty(t, updated.HeaderKeys)

	_, err = mut.Delete(ctx, created.ID)
	require.NoError(t, err)
}
