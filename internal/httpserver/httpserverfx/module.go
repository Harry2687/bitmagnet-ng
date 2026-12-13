package httpserverfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/config/configfx"
	"github.com/Harry2687/bitmagnet-ng/internal/httpserver"
	"github.com/Harry2687/bitmagnet-ng/internal/httpserver/cors"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"http_server",
		configfx.NewConfigModule[httpserver.Config]("http_server", httpserver.NewDefaultConfig()),
		fx.Provide(
			httpserver.New,
			cors.New,
		),
	)
}
