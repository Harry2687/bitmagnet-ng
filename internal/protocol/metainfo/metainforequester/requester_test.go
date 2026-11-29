package metainforequester

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/peer_protocol"
	"github.com/stretchr/testify/assert"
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

func encodeMetadataFrame(t *testing.T, msgType, piece int, payload []byte) []byte {
	t.Helper()

	header, err := bencode.Marshal(extDict{
		MsgType: msgType,
		Piece:   piece,
	})
	require.NoError(t, err)

	bodyLen := 2 + len(header) + len(payload)
	buf := make([]byte, 4+bodyLen)
	binary.BigEndian.PutUint32(buf[:4], uint32(bodyLen))

	buf[4] = byte(peer_protocol.Extended)
	buf[5] = 0x01
	copy(buf[6:], header)
	copy(buf[6+len(header):], payload)

	return buf
}

func TestReadAllPieces_OutOfOrderAndValidation(t *testing.T) {
	t.Parallel()

	piece0 := bytes.Repeat([]byte{'a'}, metadataPieceSize)
	piece1 := bytes.Repeat([]byte{'b'}, 123)
	totalSize := uint(len(piece0) + len(piece1))

	t.Run("accepts out-of-order pieces", func(t *testing.T) {
		t.Parallel()

		var stream bytes.Buffer

		stream.Write(encodeMetadataFrame(t, 1, 1, piece1))
		stream.Write(encodeMetadataFrame(t, 1, 0, piece0))

		got, err := readAllPieces(&stream, totalSize)
		require.NoError(t, err)
		assert.Equal(t, append(append([]byte(nil), piece0...), piece1...), got)
	})

	t.Run("rejects negative piece index without panicking", func(t *testing.T) {
		t.Parallel()

		stream := bytes.NewBuffer(encodeMetadataFrame(t, 1, -1, piece0))
		_, err := readAllPieces(stream, totalSize)
		require.ErrorContains(t, err, "out of range")
	})

	t.Run("rejects out-of-bounds piece index without panicking", func(t *testing.T) {
		t.Parallel()

		stream := bytes.NewBuffer(encodeMetadataFrame(t, 1, 99, piece0))
		_, err := readAllPieces(stream, totalSize)
		require.ErrorContains(t, err, "out of range")
	})

	t.Run("rejects duplicate piece index", func(t *testing.T) {
		t.Parallel()

		var stream bytes.Buffer

		stream.Write(encodeMetadataFrame(t, 1, 0, piece0))
		stream.Write(encodeMetadataFrame(t, 1, 0, piece0))

		_, err := readAllPieces(&stream, totalSize)
		require.ErrorContains(t, err, "duplicate metadata piece")
	})

	t.Run("rejects invalid piece length", func(t *testing.T) {
		t.Parallel()

		stream := bytes.NewBuffer(encodeMetadataFrame(t, 1, 0, []byte("short")))
		_, err := readAllPieces(stream, totalSize)
		require.ErrorContains(t, err, "invalid length")
	})

	t.Run("rejects peer rejection frame", func(t *testing.T) {
		t.Parallel()

		stream := bytes.NewBuffer(encodeMetadataFrame(t, 2, 0, nil))
		_, err := readAllPieces(stream, totalSize)
		require.ErrorContains(t, err, "rejected")
	})
}
