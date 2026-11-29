//go:build !windows

package server

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestAddrPortToSockaddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		addr    netip.AddrPort
		isIPv6  bool
		want    unix.Sockaddr
		wantErr bool
	}{
		{
			name:   "IPv4-mapped IPv6 is unmapped on IPv4 socket",
			addr:   netip.AddrPortFrom(netip.MustParseAddr("::ffff:1.2.3.4"), 6881),
			isIPv6: false,
			want:   &unix.SockaddrInet4{Addr: [4]byte{1, 2, 3, 4}, Port: 6881},
		},
		{
			name:   "pure IPv4 on IPv4 socket",
			addr:   netip.AddrPortFrom(netip.MustParseAddr("1.2.3.4"), 6881),
			isIPv6: false,
			want:   &unix.SockaddrInet4{Addr: [4]byte{1, 2, 3, 4}, Port: 6881},
		},
		{
			name:    "pure IPv6 rejected on IPv4 socket",
			addr:    netip.AddrPortFrom(netip.MustParseAddr("2001:db8::1"), 6881),
			isIPv6:  false,
			wantErr: true,
		},
		{
			name:   "pure IPv6 on IPv6 socket",
			addr:   netip.AddrPortFrom(netip.MustParseAddr("2001:db8::1"), 6881),
			isIPv6: true,
			want:   &unix.SockaddrInet6{Addr: netip.MustParseAddr("2001:db8::1").As16(), Port: 6881},
		},
		{
			name:   "IPv4 mapped to IPv6 on dual-stack socket",
			addr:   netip.AddrPortFrom(netip.MustParseAddr("1.2.3.4"), 6881),
			isIPv6: true,
			want:   &unix.SockaddrInet6{Addr: netip.MustParseAddr("::ffff:1.2.3.4").As16(), Port: 6881},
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

			got, err := addrPortToSockaddr(tt.addr, tt.isIPv6)

			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSockaddrToAddrPort(t *testing.T) {
	t.Parallel()

	t.Run("IPv4 sockaddr", func(t *testing.T) {
		t.Parallel()

		got, err := sockaddrToAddrPort(&unix.SockaddrInet4{
			Addr: [4]byte{1, 2, 3, 4},
			Port: 6881,
		})
		require.NoError(t, err)
		assert.Equal(t, netip.MustParseAddrPort("1.2.3.4:6881"), got)
	})

	t.Run("IPv4-mapped IPv6 sockaddr is unmapped", func(t *testing.T) {
		t.Parallel()

		got, err := sockaddrToAddrPort(&unix.SockaddrInet6{
			Addr: netip.MustParseAddr("::ffff:1.2.3.4").As16(),
			Port: 6881,
		})
		require.NoError(t, err)
		assert.True(t, got.Addr().Is4())
		assert.Equal(t, netip.MustParseAddrPort("1.2.3.4:6881"), got)
	})

	t.Run("pure IPv6 sockaddr", func(t *testing.T) {
		t.Parallel()

		got, err := sockaddrToAddrPort(&unix.SockaddrInet6{
			Addr: netip.MustParseAddr("2001:db8::1").As16(),
			Port: 6881,
		})
		require.NoError(t, err)
		assert.True(t, got.Addr().Is6())
		assert.Equal(t, netip.MustParseAddrPort("[2001:db8::1]:6881"), got)
	})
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

func TestIgnoreReadFromError(t *testing.T) {
	t.Parallel()

	assert.True(t, ignoreReadFromError(unix.EINTR))
	assert.True(t, ignoreReadFromError(unix.EAGAIN))
	assert.True(t, ignoreReadFromError(unix.ECONNREFUSED))
	assert.True(t, ignoreReadFromError(unix.EHOSTUNREACH))
	assert.True(t, ignoreReadFromError(unix.ENETUNREACH))
	assert.True(t, ignoreReadFromError(unix.ENOBUFS))
	assert.False(t, ignoreReadFromError(unix.EBADF))
}
