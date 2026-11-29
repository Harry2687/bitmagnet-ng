package cache

import (
	"context"
	"net/netip"
	"testing"
	"time"

	caches "github.com/mgdigital/gorm-cache/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type cachedSampleRow struct {
	Name      string
	Tags      []string
	CreatedAt time.Time
	Addr      netip.Addr
}

func TestInMemoryCacher_DeepCopiesAndEvictsOnNoCache(t *testing.T) {
	t.Parallel()

	res := NewInMemoryCacher(Params{
		Config: Config{
			MaxKeys: 100,
			TTL:     time.Minute,
		},
		Logger: zap.NewNop().Sugar(),
	})

	cachedCtx := context.WithValue(t.Context(), ModeKey, ModeCached)
	noCacheCtx := context.WithValue(t.Context(), ModeKey, ModeNoCache)

	ts := time.Date(2026, 5, 1, 12, 30, 0, 0, time.UTC)
	addr := netip.MustParseAddr("192.0.2.1")
	orig := []cachedSampleRow{{
		Name:      "original",
		Tags:      []string{"a", "b"},
		CreatedAt: ts,
		Addr:      addr,
	}}

	require.NoError(t, res.Cacher.Store(cachedCtx, "k1", &caches.Query{
		Dest:         &orig,
		RowsAffected: 1,
	}))

	// Mutating original slice after Store must not affect cached entry.
	orig[0].Name = "mutated-after-store"
	orig[0].Tags[0] = "z"

	hit1 := res.Cacher.Get(cachedCtx, "k1")
	require.NotNil(t, hit1)

	rows1, ok := hit1.Dest.(*[]cachedSampleRow)
	require.True(t, ok)
	require.Len(t, *rows1, 1)
	assert.Equal(t, "original", (*rows1)[0].Name)
	assert.Equal(t, []string{"a", "b"}, (*rows1)[0].Tags)
	assert.True(t, ts.Equal((*rows1)[0].CreatedAt))
	assert.Equal(t, addr, (*rows1)[0].Addr)

	// Mutating returned hit must not affect subsequent hits.
	(*rows1)[0].Name = "mutated-after-get"
	(*rows1)[0].Tags[1] = "y"

	hit2 := res.Cacher.Get(cachedCtx, "k1")
	require.NotNil(t, hit2)

	rows2, ok := hit2.Dest.(*[]cachedSampleRow)
	require.True(t, ok)
	assert.Equal(t, "original", (*rows2)[0].Name)
	assert.Equal(t, []string{"a", "b"}, (*rows2)[0].Tags)

	// ModeNoCache must return nil and evict the stale entry.
	assert.Nil(t, res.Cacher.Get(noCacheCtx, "k1"))
	assert.Nil(t, res.Cacher.Get(cachedCtx, "k1"))
}
