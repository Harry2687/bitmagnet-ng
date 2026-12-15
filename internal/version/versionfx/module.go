package versionfx

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/version"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/version/healthcheck"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"version",
		fx.Provide(fx.Annotated{
			Name: "app_version",
			Target: func() string {
				v := version.GitTag
				if v == "" {
					v = "unknown"
				}
				return v
			},
		}),
		fx.Provide(healthcheck.New),
	)
}
