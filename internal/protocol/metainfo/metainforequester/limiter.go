package metainforequester

import (
	"context"
	"net/netip"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/concurrency"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

type requestLimiter struct {
	requester Requester
	limiter   concurrency.TypedKeyedLimiter[netip.Addr]
	sem       chan struct{}
}

func (r requestLimiter) Request(ctx context.Context, infoHash protocol.ID, node netip.AddrPort) (Response, error) {
	if limitErr := r.limiter.Wait(ctx, node.Addr().Unmap()); limitErr != nil {
		return Response{}, limitErr
	}

	if r.sem != nil {
		select {
		case r.sem <- struct{}{}:
			defer func() {
				<-r.sem
			}()
		case <-ctx.Done():
			return Response{}, ctx.Err()
		}
	}

	return r.requester.Request(ctx, infoHash, node)
}
