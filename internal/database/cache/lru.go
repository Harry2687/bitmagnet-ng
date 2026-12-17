package cache

import (
	"context"
	"reflect"

	"github.com/hashicorp/golang-lru/v2/expirable"
	caches "github.com/mgdigital/gorm-cache/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	Config Config
	Logger *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Cacher caches.Cacher
}

func NewInMemoryCacher(p Params) Result {
	return Result{
		Cacher: &inMemoryCacher{
			lru: expirable.NewLRU[string, *caches.Query](
				int(p.Config.MaxKeys),
				nil,
				p.Config.TTL,
			),
			logger: p.Logger.Named("gorm_cache"),
		},
	}
}

type Mode int

const (
	// ModeNoCache the query will not be satisfied from the cache,
	// and any existing cache entry will be removed to avoid stale results in future (default)
	ModeNoCache Mode = iota
	// ModeCached the query will be satisfied from the cache if possible,
	// otherwise the result will be stored in the cache
	ModeCached
	// ModeWarm the query will not be satisfied from the cache,
	// but the result will be stored in the cache for future queries using ModeCached
	ModeWarm
)

type modeKey string

// The ModeKey context value specifies the caching Mode for a particular query.
// I don't really like storing this in the context, but it's the simplest way for now.
const ModeKey modeKey = "gorm_cache_mode"

type inMemoryCacher struct {
	lru    *expirable.LRU[string, *caches.Query]
	logger *zap.SugaredLogger
}

func (c *inMemoryCacher) Get(ctx context.Context, key string) *caches.Query {
	m := cacheModeFromContext(ctx)
	if m == ModeNoCache {
		c.lru.Remove(key)
		return nil
	}

	if m == ModeWarm {
		return nil
	}

	val, ok := c.lru.Get(key)
	if !ok {
		return nil
	}

	c.logger.Debugw("cache hit", "key", key)

	return cloneQuery(val)
}

func (c *inMemoryCacher) Store(ctx context.Context, key string, val *caches.Query) error {
	m := cacheModeFromContext(ctx)
	if m == ModeCached || m == ModeWarm {
		c.lru.Add(key, cloneQuery(val))
	}

	return nil
}

func cacheModeFromContext(ctx context.Context) Mode {
	ctxValue := ctx.Value(ModeKey)

	m, isOk := ctxValue.(Mode)
	if !isOk {
		return ModeNoCache
	}

	return m
}

func cloneQuery(q *caches.Query) *caches.Query {
	if q == nil {
		return nil
	}

	cloned := &caches.Query{
		RowsAffected: q.RowsAffected,
	}

	if q.Dest != nil {
		cloned.Dest = cloneValue(reflect.ValueOf(q.Dest)).Interface()
	}

	return cloned
}

func cloneValue(v reflect.Value) reflect.Value {
	if !v.IsValid() {
		return v
	}

	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}

		dst := reflect.New(v.Type().Elem())
		dst.Elem().Set(cloneValue(v.Elem()))

		return dst
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}

		dst := reflect.MakeSlice(v.Type(), v.Len(), v.Len())

		for i := range v.Len() {
			dst.Index(i).Set(cloneValue(v.Index(i)))
		}

		return dst
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}

		dst := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()

		for iter.Next() {
			dst.SetMapIndex(cloneValue(iter.Key()), cloneValue(iter.Value()))
		}

		return dst
	case reflect.Struct:
		// Copy the full struct first so unexported fields (e.g. time.Time, netip.Addr) are preserved,
		// then recursively clone exported fields that may contain mutable reference types.
		dst := reflect.New(v.Type()).Elem()
		dst.Set(v)

		for i := range v.NumField() {
			f := dst.Field(i)
			if f.CanSet() {
				f.Set(cloneValue(v.Field(i)))
			}
		}

		return dst
	case reflect.Array:
		dst := reflect.New(v.Type()).Elem()

		for i := range v.Len() {
			dst.Index(i).Set(cloneValue(v.Index(i)))
		}

		return dst
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}

		return cloneValue(v.Elem())
	default:
		return v
	}
}
