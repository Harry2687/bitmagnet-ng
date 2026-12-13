package dhtfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/config/configfx"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol/dht/responder"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol/dht/server"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"dht",
		configfx.NewConfigModule[server.Config]("dht_server", server.NewDefaultConfig()),
		configfx.NewConfigModule[responder.Config]("dht_responder", responder.NewDefaultConfig()),
		fx.Provide(
			fx.Annotated{
				Name:   "dht_node_id",
				Target: protocol.RandomNodeIDWithClientSuffix,
			},
			client.New,
			ktable.New,
			responder.New,
			server.New,
		),
	)
}
