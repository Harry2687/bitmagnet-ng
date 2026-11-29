package dht

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnmarshalNodeAddr(t *testing.T) {
	t.Parallel()

	t.Run("valid IPv4 compact addr", func(t *testing.T) {
		t.Parallel()

		var na NodeAddr

		require.NoError(t, na.UnmarshalBinary([]byte("\x01\x02\x03\x04\x05\x06")))
		assert.Equal(t, "1.2.3.4", na.IP.String())
		assert.Equal(t, 0x0506, na.Port)
	})

	t.Run("valid IPv6 compact addr", func(t *testing.T) {
		t.Parallel()

		ip := netip.MustParseAddr("2001:db8::1").As16()
		raw := append(ip[:], 0x1a, 0xe1)

		var na NodeAddr

		require.NoError(t, na.UnmarshalBinary(raw))
		assert.Equal(t, "2001:db8::1", na.IP.String())
		assert.Equal(t, 6881, na.Port)
	})

	t.Run("rejects malformed lengths without panicking", func(t *testing.T) {
		t.Parallel()

		for _, length := range []int{0, 1, 2, 5, 7, 17, 19} {
			var na NodeAddr

			err := na.UnmarshalBinary(make([]byte, length))
			require.Error(t, err, "length=%d", length)
		}
	})
}

func TestUnmarshalNodeInfo_RejectsMalformedLengths(t *testing.T) {
	t.Parallel()

	for _, length := range []int{0, 1, 20, 25, 27, 37, 39} {
		var ni NodeInfo

		err := ni.UnmarshalBinary(make([]byte, length))
		require.Error(t, err, "length=%d", length)
	}
}
