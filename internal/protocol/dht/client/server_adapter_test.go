package client

import (
	"net/netip"
	"testing"

	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht"
	"github.com/stretchr/testify/assert"
)

func TestExtractNodes(t *testing.T) {
	t.Parallel()

	n4 := dht.RandomNodeInfo(4)
	n6 := dht.RandomNodeInfo(16)

	t.Run("empty returns nil", func(t *testing.T) {
		t.Parallel()

		assert.Nil(t, extractNodes(dht.Msg{R: &dht.Return{}}))
	})

	t.Run("extracts both IPv4 and IPv6 nodes", func(t *testing.T) {
		t.Parallel()

		got := extractNodes(dht.Msg{
			R: &dht.Return{
				Nodes:  dht.CompactIPv4NodeInfo{n4},
				Nodes6: dht.CompactIPv6NodeInfo{n6},
			},
		})
		assert.Equal(t, []NodeInfo{
			{ID: n4.ID, Addr: n4.Addr.ToAddrPort()},
			{ID: n6.ID, Addr: n6.Addr.ToAddrPort()},
		}, got)
		assert.True(t, got[0].Addr.Addr().Is4())
		assert.True(t, got[1].Addr.Addr().Is6())
	})

	t.Run("extracts IPv6-only nodes", func(t *testing.T) {
		t.Parallel()

		addr := netip.MustParseAddrPort("[2001:db8::1]:6881")
		node6 := dht.NodeInfo{
			ID:   n6.ID,
			Addr: dht.NewNodeAddrFromAddrPort(addr),
		}
		got := extractNodes(dht.Msg{
			R: &dht.Return{
				Nodes6: dht.CompactIPv6NodeInfo{node6},
			},
		})
		assert.Equal(t, []NodeInfo{
			{ID: n6.ID, Addr: addr},
		}, got)
	})
}
