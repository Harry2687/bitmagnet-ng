package server

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/responder"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"golang.org/x/time/rate"
)

type Params struct {
	fx.In
	Config    Config
	Responder responder.Responder
	Logger    *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Server            lazy.Lazy[Server]
	LastResponses     *concurrency.AtomicValue[LastResponses] `name:"dht_server_last_responses"`
	AppHook           fx.Hook                                 `group:"app_hooks"`
	QueryDuration     prometheus.Collector                    `group:"prometheus_collectors"`
	QuerySuccessTotal prometheus.Collector                    `group:"prometheus_collectors"`
	QueryErrorTotal   prometheus.Collector                    `group:"prometheus_collectors"`
	QueryConcurrency  prometheus.Collector                    `group:"prometheus_collectors"`
}

const (
	namespace = "bitmagnet"
	subsystem = "dht_server"
)

func New(p Params) Result {
	lastResponses := &concurrency.AtomicValue[LastResponses]{}
	collector := newPrometheusCollector()
	ls := lazy.New(func() (Server, error) {
		addr, addrErr := p.Config.ListenAddr()
		if addrErr != nil {
			return nil, fmt.Errorf("invalid dht_server.addr %q: %w", p.Config.Addr, addrErr)
		}

		sock, sockErr := NewSocket(addr.Is6())
		if sockErr != nil {
			return nil, fmt.Errorf("could not create socket: %w", sockErr)
		}

		rl := p.Config.normalizedRateLimit()

		s := queryLimiter{
			server: prometheusServerWrapper{
				prometheusCollector: collector,
				server: healthCollector{
					baseServer: &server{
						stopped: make(chan struct{}),
						localAddr: netip.AddrPortFrom(
							addr,
							p.Config.Port,
						),
						socket:           sock,
						queries:          make(map[queryKey]chan dht.RecvMsg),
						queryWorkers:     defaultQueryWorkers,
						queryQueueSize:   defaultQueryQueueSize,
						queryTimeout:     p.Config.QueryTimeout,
						responder:        p.Responder,
						responderTimeout: time.Second * 5,
						idIssuer:         &variantIDIssuer{},
						logger:           p.Logger.Named(subsystem),
					},
					lastResponses: lastResponses,
				},
			},
			queryLimiter: concurrency.NewAddrKeyedLimiter(
				rate.Every(rl.WindowSize),
				rl.Burst,
				rl.Size,
				rl.TTL,
			),
		}
		if err := s.start(); err != nil {
			_ = sock.Close()
			return nil, fmt.Errorf("could not start server: %w", err)
		}

		return s, nil
	})

	return Result{
		Server: ls,
		AppHook: fx.Hook{
			OnStop: func(context.Context) error {
				return ls.IfInitialized(func(s Server) error {
					s.stop()
					return nil
				})
			},
		},
		LastResponses:     lastResponses,
		QueryDuration:     collector.queryDuration,
		QuerySuccessTotal: collector.querySuccessTotal,
		QueryErrorTotal:   collector.queryErrorTotal,
		QueryConcurrency:  collector.queryConcurrency,
	}
}
