package client

import (
	"net"
	"net/netip"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/stretchr/testify/assert"
)

func TestExtractNodes(t *testing.T) {
	t.Parallel()

	id4 := protocol.RandomNodeID()
	id6 := protocol.RandomNodeID()
	addr4 := netip.MustParseAddrPort("192.0.2.1:6881")
	addr6 := netip.MustParseAddrPort("[2001:db8::1]:6881")
	n4 := dht.NodeInfo{ID: id4, Addr: dht.NewNodeAddrFromAddrPort(addr4)}
	n6 := dht.NodeInfo{ID: id6, Addr: dht.NewNodeAddrFromAddrPort(addr6)}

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
			{ID: id4, Addr: addr4},
			{ID: id6, Addr: addr6},
		}, got)
		assert.True(t, got[0].Addr.Addr().Is4())
		assert.True(t, got[1].Addr.Addr().Is6())
	})

	t.Run("skips invalid and zero-port entries", func(t *testing.T) {
		t.Parallel()

		got := extractNodes(dht.Msg{
			R: &dht.Return{
				Nodes: dht.CompactIPv4NodeInfo{
					{ID: id4, Addr: dht.NodeAddr{IP: nil, Port: 6881}},
					{ID: id4, Addr: dht.NodeAddr{IP: net.IPv4(1, 2, 3, 4).To4(), Port: 0}},
					n4,
				},
			},
		})
		assert.Equal(t, []NodeInfo{{ID: id4, Addr: addr4}}, got)
	})
}

func TestExtractValues(t *testing.T) {
	t.Parallel()

	valid := netip.MustParseAddrPort("192.0.2.10:51413")
	got := extractValues(dht.Msg{
		R: &dht.Return{
			Values: []dht.NodeAddr{
				{IP: nil, Port: 6881},
				{IP: net.IPv4(192, 0, 2, 10).To4(), Port: 0},
				dht.NewNodeAddrFromAddrPort(valid),
			},
		},
	})
	assert.Equal(t, []netip.AddrPort{valid}, got)
}
