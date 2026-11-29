package responder

import (
	"context"
	"net/netip"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht/ktable"
)

// responderNodeDiscovery attempts to add nodes and announced infohashes from incoming requests
// to the crawler's discovery channels.
type responderNodeDiscovery struct {
	responder        Responder
	discoveredNodes  chan<- ktable.Node
	discoveredHashes chan<- ktable.DiscoveredHash
}

func (r responderNodeDiscovery) Respond(ctx context.Context, msg dht.RecvMsg) (dht.Return, error) {
	ret, err := r.responder.Respond(ctx, msg)
	if err == nil && msg.Msg.A != nil {
		if r.discoveredHashes != nil && msg.Msg.Q == dht.QAnnouncePeer && !msg.Msg.A.InfoHash.IsZero() {
			peer := netip.AddrPortFrom(msg.From.Addr().Unmap(), msg.AnnouncePort())
			if peer.IsValid() && peer.Port() > 0 {
				select {
				case r.discoveredHashes <- ktable.DiscoveredHash{
					InfoHash: msg.Msg.A.InfoHash,
					Peer:     peer,
				}:
				default:
				}
			}
		}

		go func() {
			// wait for up to a second
			cancelCtx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			select {
			case <-cancelCtx.Done():
			case r.discoveredNodes <- ktable.NewNode(msg.Msg.A.ID, msg.From):
			}
		}()
	}

	return ret, err
}
