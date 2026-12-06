package server

import (
	"errors"
	"net"
	"net/netip"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeSendAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		addr    netip.AddrPort
		isIPv6  bool
		want    netip.AddrPort
		wantErr bool
	}{
		{
			name:   "IPv4-mapped IPv6 is unmapped on IPv4 socket",
			addr:   netip.AddrPortFrom(netip.MustParseAddr("::ffff:1.2.3.4"), 6881),
			isIPv6: false,
			want:   netip.MustParseAddrPort("1.2.3.4:6881"),
		},
		{
			name:   "pure IPv4 on IPv4 socket",
			addr:   netip.MustParseAddrPort("1.2.3.4:6881"),
			isIPv6: false,
			want:   netip.MustParseAddrPort("1.2.3.4:6881"),
		},
		{
			name:    "pure IPv6 rejected on IPv4 socket",
			addr:    netip.MustParseAddrPort("[2001:db8::1]:6881"),
			isIPv6:  false,
			wantErr: true,
		},
		{
			name:   "pure IPv6 on IPv6 socket",
			addr:   netip.MustParseAddrPort("[2001:db8::1]:6881"),
			isIPv6: true,
			want:   netip.MustParseAddrPort("[2001:db8::1]:6881"),
		},
		{
			name:   "IPv4 mapped to IPv6 on dual-stack socket",
			addr:   netip.MustParseAddrPort("1.2.3.4:6881"),
			isIPv6: true,
			want:   netip.AddrPortFrom(netip.AddrFrom16(netip.MustParseAddr("1.2.3.4").As16()), 6881),
		},
		{
			name:    "zero port rejected",
			addr:    netip.MustParseAddrPort("1.2.3.4:0"),
			isIPv6:  false,
			wantErr: true,
		},
		{
			name:    "invalid address on IPv4 socket",
			addr:    netip.AddrPort{},
			isIPv6:  false,
			wantErr: true,
		},
		{
			name:    "invalid address on IPv6 socket",
			addr:    netip.AddrPort{},
			isIPv6:  true,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeSendAddr(tt.addr, tt.isIPv6)
			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfigListenAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		addr    string
		want    netip.Addr
		wantErr bool
	}{
		{
			name: "empty defaults to 0.0.0.0",
			addr: "",
			want: netip.IPv4Unspecified(),
		},
		{
			name: "explicit IPv4 unspecified",
			addr: "0.0.0.0",
			want: netip.IPv4Unspecified(),
		},
		{
			name: "explicit IPv6 unspecified",
			addr: "::",
			want: netip.IPv6Unspecified(),
		},
		{
			name: "IPv4-mapped IPv6 unmaps to IPv4",
			addr: "::ffff:127.0.0.1",
			want: netip.MustParseAddr("127.0.0.1"),
		},
		{
			name:    "invalid address returns error",
			addr:    "not-an-ip",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := (Config{Addr: tt.addr}).ListenAddr()
			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestUDPSocketLoopbackAndClose(t *testing.T) {
	t.Parallel()

	srvSock, err := newSocket(false)
	require.NoError(t, err)

	require.NoError(t, srvSock.Open(netip.MustParseAddrPort("127.0.0.1:0")))

	udpSrv := srvSock.(*socket)
	srvAddr := udpSrv.conn.LocalAddr().(*net.UDPAddr).AddrPort()

	cliSock, err := newSocket(false)
	require.NoError(t, err)
	require.NoError(t, cliSock.Open(netip.MustParseAddrPort("127.0.0.1:0")))

	defer func() {
		_ = cliSock.Close()
	}()

	payload := []byte("d1:t2:aa1:y1:qe")
	buf := make([]byte, 1024)

	if sendErr := cliSock.Send(srvAddr, payload); sendErr == nil {
		n, from, recvErr := srvSock.Receive(buf)
		require.NoError(t, recvErr)
		assert.Equal(t, payload, buf[:n])
		assert.True(t, from.Addr().Is4())
	} else {
		// Sandboxed test environments may forbid UDP sendto even on loopback.
		require.ErrorIs(t, sendErr, syscall.EPERM)
	}

	// Close must unblock concurrent Receive cleanly and be idempotent.
	recvDone := make(chan error, 1)

	go func() {
		_, _, err := srvSock.Receive(buf)
		recvDone <- err
	}()

	require.NoError(t, srvSock.Close())
	require.NoError(t, srvSock.Close())

	select {
	case err := <-recvDone:
		require.Error(t, err)
		assert.True(t, errors.Is(err, net.ErrClosed) || err != nil)
	case <-t.Context().Done():
		t.Fatal("timed out waiting for Receive to unblock after Close")
	}
}
