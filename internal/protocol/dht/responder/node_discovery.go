package responder

import (
	"context"
	"net/netip"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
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
					Node:     msg.From,
				}:
				default:
				}
			}
		}

		select {
		case r.discoveredNodes <- ktable.NewNode(msg.Msg.A.ID, msg.From):
		default:
		}
	}

	return ret, err
}
