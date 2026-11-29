package metainforequester

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRequesterConnect_RejectsInvalidPeerAddr(t *testing.T) {
	t.Parallel()

	r := requester{
		dialer: &net.Dialer{
			Timeout:  time.Second,
			Resolver: newNoDNSResolver(),
		},
	}

	_, err := r.connect(t.Context(), netip.AddrPort{})
	require.Error(t, err)

	_, err = r.connect(t.Context(), netip.MustParseAddrPort("127.0.0.1:0"))
	require.Error(t, err)
}

func TestNoDNSResolver_BlocksHostnameLookups(t *testing.T) {
	t.Parallel()

	resolver := newNoDNSResolver()
	_, err := resolver.LookupHost(t.Context(), "example.com")
	require.ErrorContains(t, err, errDNSDisabled.Error())
}
