package metainforequester

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/time/rate"
)

var errDNSDisabled = errors.New("DNS lookups are disabled for peer metadata connections")

// newNoDNSResolver returns a net.Resolver that rejects any DNS query.
// Metadata peer connections always dial IP literals, so DNS must never be invoked.
func newNoDNSResolver() *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			return nil, errDNSDisabled
		},
	}
}

type Params struct {
	fx.In
	Config Config
	Logger *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Requester           Requester
	RequestDuration     prometheus.Collector `group:"prometheus_collectors"`
	RequestSuccessTotal prometheus.Collector `group:"prometheus_collectors"`
	RequestErrorTotal   prometheus.Collector `group:"prometheus_collectors"`
	RequestConcurrency  prometheus.Collector `group:"prometheus_collectors"`
}

func New(p Params) Result {
	collector := newPrometheusCollector(requester{
		clientID: protocol.RandomPeerID(),
		timeout:  p.Config.RequestTimeout,
		dialer: &net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: -1,
			Resolver:  newNoDNSResolver(),
		},
	})

	keySize := p.Config.KeyMutexSize
	if keySize <= 0 {
		keySize = 1000
	}

	var sem chan struct{}
	if p.Config.MaxConcurrentRequests > 0 {
		sem = make(chan struct{}, p.Config.MaxConcurrentRequests)
	}

	return Result{
		Requester: requestLimiter{
			requester: requestLogger{
				requester: collector,
				// we make way to many requests to usefully log everything, but having a sample is
				// helpful:
				logger: p.Logger.WithOptions(zap.WrapCore(func(core zapcore.Core) zapcore.Core {
					return zapcore.NewSamplerWithOptions(core, time.Minute, 10, 0)
				})).Named("meta_info_requester"),
			},
			limiter: concurrency.NewAddrKeyedLimiter(rate.Every(time.Second/2), 4, keySize, time.Second*20),
			sem:     sem,
		},
		RequestDuration:     collector.requestDuration,
		RequestSuccessTotal: collector.requestSuccessTotal,
		RequestErrorTotal:   collector.requestErrorTotal,
		RequestConcurrency:  collector.requestConcurrency,
	}
}
