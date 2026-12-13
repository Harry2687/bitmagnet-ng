package tmdbhealthcheck

import (
	"context"
	"time"

	"github.com/Harry2687/bitmagnet-ng/internal/health"
	"github.com/Harry2687/bitmagnet-ng/internal/lazy"
	"github.com/Harry2687/bitmagnet-ng/internal/tmdb"
)

func NewCheck(
	enabled bool,
	client lazy.Lazy[tmdb.Client],
) health.Check {
	return health.Check{
		Name:    "tmdb",
		Timeout: time.Second * 30,
		IsActive: func() bool {
			return enabled
		},
		Check: func(ctx context.Context) error {
			c, err := client.Get()
			if err != nil {
				return err
			}
			return c.ValidateAPIKey(ctx)
		},
	}
}
