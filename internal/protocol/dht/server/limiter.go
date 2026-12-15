package server

import (
	"context"
	"net/netip"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
)

type queryLimiter struct {
	server       Server
	queryLimiter concurrency.TypedKeyedLimiter[netip.Addr]
}

func (s queryLimiter) start() error {
	return s.server.start()
}

func (s queryLimiter) stop() {
	s.server.stop()
}

func (s queryLimiter) Query(
	ctx context.Context,
	addr netip.AddrPort,
	q string,
	args dht.MsgArgs,
) (r dht.RecvMsg, err error) {
	if limitErr := s.queryLimiter.Wait(ctx, addr.Addr().Unmap()); limitErr != nil {
		return r, limitErr
	}

	return s.server.Query(ctx, addr, q, args)
}
