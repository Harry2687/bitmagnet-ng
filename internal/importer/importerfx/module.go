package importerfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/importer"
	"github.com/Harry2687/bitmagnet-ng/internal/importer/httpserver"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"importer",
		fx.Provide(
			httpserver.New,
			importer.New,
		),
	)
}
