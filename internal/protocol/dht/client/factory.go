package client

import (
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/server"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type Params struct {
	fx.In
	NodeID       protocol.ID `name:"dht_node_id"`
	Server       lazy.Lazy[server.Server]
	ServerConfig server.Config
	Logger       *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Client lazy.Lazy[Client]
}

func New(p Params) Result {
	return Result{
		Client: lazy.New(func() (Client, error) {
			s, err := p.Server.Get()
			if err != nil {
				return nil, err
			}

			var want []dht.Want
			if listenAddr, addrErr := p.ServerConfig.ListenAddr(); addrErr == nil && listenAddr.Is6() {
				want = []dht.Want{dht.WantNodes, dht.WantNodes6}
			}

			return clientLogger{
				client: serverAdapter{
					nodeID: p.NodeID,
					server: s,
					want:   want,
				},
				// we make way to many queries to usefully log everything, but having a sample is
				// helpful:
				logger: p.Logger.WithOptions(zap.WrapCore(func(core zapcore.Core) zapcore.Core {
					return zapcore.NewSamplerWithOptions(core, time.Minute, 10, 0)
				})).Named("dht_client"),
			}, nil
		}),
	}
}
