package metainforequester

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/peer_protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
)

type Requester interface {
	Request(context.Context, protocol.ID, netip.AddrPort) (Response, error)
}

type requester struct {
	clientID protocol.ID
	timeout  time.Duration
	dialer   *net.Dialer
}

type ExtensionBit uint

// https://www.bittorrent.org/beps/bep_0004.html
// https://wiki.theory.org/BitTorrentSpecification.html#Reserved_Bytes
const (
	// ExtensionBitDht http://www.bittorrent.org/beps/bep_0005.html
	ExtensionBitDht = 0
	// ExtensionBitFast http://www.bittorrent.org/beps/bep_0006.html
	ExtensionBitFast = 2
	// ExtensionBitV2 "Hybrid torrent legacy to v2 upgrade"
	ExtensionBitV2                           = 7
	ExtensionBitAzureusExtensionNegotiation1 = 16
	ExtensionBitAzureusExtensionNegotiation2 = 17
	// ExtensionBitLtep LibTorrent Extension Protocol, http://www.bittorrent.org/beps/bep_0010.html
	ExtensionBitLtep = 20
	// ExtensionBitLocationAwareProtocol https://wiki.theory.org/BitTorrent_Location-aware_Protocol_1
	ExtensionBitLocationAwareProtocol = 43
	// ExtensionBitAzureusMessagingProtocol https://www.bittorrent.org/beps/bep_0004.html
	ExtensionBitAzureusMessagingProtocol = 63
)

type PeerExtensionBits [8]byte

func NewPeerExtensionBits(bits ...ExtensionBit) (ret PeerExtensionBits) {
	for _, b := range bits {
		ret = ret.WithBit(b, true)
	}

	return
}

func (pex PeerExtensionBits) WithBit(bit ExtensionBit, on bool) PeerExtensionBits {
	if on {
		pex[7-bit/8] |= 1 << (bit % 8)
	} else {
		pex[7-bit/8] &^= 1 << (bit % 8)
	}

	return pex
}

func (pex PeerExtensionBits) GetBit(bit ExtensionBit) bool {
	return pex[7-bit/8]&(1<<(bit%8)) != 0
}

type HandshakeInfo struct {
	PeerID            protocol.ID
	PeerExtensionBits PeerExtensionBits
}

type Response struct {
	HandshakeInfo
	Info metainfo.Info
}

func (r requester) Request(ctx context.Context, infoHash protocol.ID, addr netip.AddrPort) (Response, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	conn, connErr := r.connect(timeoutCtx, addr)
	if connErr != nil {
		return Response{}, connErr
	}

	defer func() {
		_ = conn.Close()
	}()

	hsInfo, btHandshakeErr := btHandshake(conn, infoHash, r.clientID)
	if btHandshakeErr != nil {
		return Response{}, btHandshakeErr
	}

	metadataSize, utMetadata, exHandshakeErr := exHandshake(conn)
	if exHandshakeErr != nil {
		return Response{}, exHandshakeErr
	}

	if requestAllPiecesErr := requestAllPieces(conn, metadataSize, utMetadata); requestAllPiecesErr != nil {
		return Response{}, requestAllPiecesErr
	}

	pieces, readAllPiecesErr := readAllPieces(conn, metadataSize)
	if readAllPiecesErr != nil {
		return Response{}, readAllPiecesErr
	}

	parsed, parseErr := metainfo.ParseMetaInfoBytes(infoHash, pieces)
	if parseErr != nil {
		return Response{}, parseErr
	}

	return Response{
		HandshakeInfo: hsInfo,
		Info:          parsed,
	}, nil
}

func (r requester) connect(ctx context.Context, addr netip.AddrPort) (conn *net.TCPConn, err error) {
	if !addr.IsValid() || addr.Port() == 0 {
		return nil, errors.New("invalid peer address")
	}

	unmapped := netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())

	network := "tcp4"
	if unmapped.Addr().Is6() {
		network = "tcp6"
	}

	c, dialErr := r.dialer.DialContext(ctx, network, unmapped.String())
	if dialErr != nil {
		err = dialErr
		return
	}

	tcpConn := c.(*net.TCPConn)
	closeConn := func() {
		_ = tcpConn.Close()
	}
	// If sec == 0, operating system discards any unsent or unacknowledged data [after Close() has been called].
	if setLingerErr := tcpConn.SetLinger(0); setLingerErr != nil {
		err = setLingerErr

		closeConn()

		return
	}

	deadline, ok := ctx.Deadline()
	if ok {
		if setDeadlineErr := tcpConn.SetDeadline(deadline); setDeadlineErr != nil {
			err = setDeadlineErr

			closeConn()

			return
		}
	}

	return tcpConn, nil
}

var myExBits = NewPeerExtensionBits(ExtensionBitDht, ExtensionBitLtep)

func btHandshake(rw io.ReadWriter, infoHash protocol.ID, clientID protocol.ID) (HandshakeInfo, error) {
	handshakeBytes := make([]byte, 0, 68)
	handshakeBytes = append(handshakeBytes, peer_protocol.Protocol...)
	handshakeBytes = append(handshakeBytes, myExBits[:]...)
	handshakeBytes = append(handshakeBytes, infoHash[:]...)
	handshakeBytes = append(handshakeBytes, clientID[:]...)

	if n, hsErr := rw.Write(handshakeBytes); hsErr != nil {
		return HandshakeInfo{}, hsErr
	} else if n != 68 {
		panic("handshake bytes must have length 68")
	}

	handshakeResponse := make([]byte, 68)
	if n, hsErr := io.ReadFull(rw, handshakeResponse); hsErr != nil {
		return HandshakeInfo{},
			fmt.Errorf("failed to read all handshake bytes (%d): %w / %s", n, hsErr, infoHash.String())
	}

	if !bytes.HasPrefix(handshakeResponse, []byte(peer_protocol.Protocol)) {
		return HandshakeInfo{}, errors.New("invalid handshake response received")
	}

	var peerExBits PeerExtensionBits

	copy(peerExBits[:], handshakeResponse[20:28])

	if !peerExBits.GetBit(ExtensionBitLtep) {
		return HandshakeInfo{}, errors.New("peer does not support the extension protocol")
	}

	var resHash protocol.ID

	copy(resHash[:], handshakeResponse[28:48])

	if resHash != infoHash {
		return HandshakeInfo{}, errors.New("infohash mismatch")
	}

	var resPeerID protocol.ID

	copy(resPeerID[:], handshakeResponse[48:68])

	return HandshakeInfo{
		PeerID:            resPeerID,
		PeerExtensionBits: peerExBits,
	}, nil
}

type rootDict struct {
	M            mDict `bencode:"m"`
	MetadataSize int   `bencode:"metadata_size"`
}

type mDict struct {
	UTMetadata int `bencode:"ut_metadata"`
}

type extDict struct {
	MsgType int `bencode:"msg_type"`
	Piece   int `bencode:"piece"`
}

const (
	maxMetadataSize         = 10 * 1024 * 1024
	metadataPieceSize       = 16 * 1024
	maxExtensionMessageSize = metadataPieceSize + 16*1024
	maxIgnoredMessages      = 1000
)

func exHandshake(rw io.ReadWriter) (metadataSize uint, utMetadata uint8, err error) {
	if _, writeErr := rw.Write([]byte("\x00\x00\x00\x1a\x14\x00d1:md11:ut_metadatai1eee")); err != nil {
		err = writeErr
		return
	}

	ignored := 0

	rExMessage, readErr := readExMessage(rw, &ignored)
	if readErr != nil {
		err = readErr
		return
	}
	// Extension Handshake has the Extension Message id = 0x00
	if rExMessage[1] != 0 {
		err = errors.New("first extension message is not an extension handshake")
		return
	}

	rRootDict := new(rootDict)
	if unmarshalErr := bencode.Unmarshal(rExMessage[2:], rRootDict); unmarshalErr != nil {
		err = unmarshalErr
		return
	}

	if 0 >= rRootDict.MetadataSize || rRootDict.MetadataSize >= maxMetadataSize {
		err = errors.New("metadata too big or its size is less than or equal zero")
		return
	}

	if 0 >= rRootDict.M.UTMetadata || rRootDict.M.UTMetadata >= 255 {
		err = errors.New("ut_metadata is not an uint8")
		return
	}

	return uint(rRootDict.MetadataSize), uint8(rRootDict.M.UTMetadata), nil
}

func requestAllPieces(w io.Writer, metadataSize uint, utMetadata uint8) error {
	nPieces := int(math.Ceil(float64(metadataSize) / math.Pow(2, 14)))

	var buf bytes.Buffer

	buf.Grow(nPieces * 32)

	var lenBuf [4]byte

	for piece := range nPieces {
		extDictDump, err := bencode.Marshal(extDict{
			MsgType: 0,
			Piece:   piece,
		})
		if err != nil { // ASSERT
			panic(err)
		}

		binary.BigEndian.PutUint32(lenBuf[:], uint32(2+len(extDictDump)))
		_, _ = buf.Write(lenBuf[:])
		_ = buf.WriteByte(byte(peer_protocol.Extended))
		_ = buf.WriteByte(utMetadata)
		_, _ = buf.Write(extDictDump)
	}

	_, writeErr := w.Write(buf.Bytes())

	return writeErr
}

func readAllPieces(r io.Reader, metadataSize uint) ([]byte, error) {
	if metadataSize == 0 || metadataSize > maxMetadataSize {
		return nil, errors.New("invalid metadata size")
	}

	numPieces := int((metadataSize + metadataPieceSize - 1) / metadataPieceSize)

	var metadataBytes []byte

	receivedPieces := make([]bool, numPieces)
	receivedCount := 0
	ignored := 0

	for receivedCount < numPieces {
		rUmMessage, err := readUmMessage(r, &ignored)
		if err != nil {
			return nil, err
		}
		// run TestDecoder() function in leech_test.go in case you have any doubts.
		rMessageBuf := bytes.NewBuffer(rUmMessage[2:])
		rExtDict := new(extDict)

		if decodeErr := bencode.NewDecoder(rMessageBuf).Decode(rExtDict); decodeErr != nil {
			return nil, decodeErr
		}

		if rExtDict.MsgType == 2 { // reject
			return nil, errors.New("remote peer rejected sending metadataBytes")
		}

		if rExtDict.MsgType != 1 {
			ignored++
			if ignored > maxIgnoredMessages {
				return nil, errors.New("too many non-data metadata messages")
			}

			continue
		}

		piece := rExtDict.Piece
		if piece < 0 || piece >= numPieces {
			return nil, fmt.Errorf("metadata piece index %d out of range [0, %d)", piece, numPieces)
		}

		if receivedPieces[piece] {
			return nil, fmt.Errorf("duplicate metadata piece %d", piece)
		}

		// Get the unread bytes!
		metadataPiece := rMessageBuf.Bytes()
		start := piece * metadataPieceSize
		expectedLen := min(metadataPieceSize, int(metadataSize)-start)

		// BEP 9: non-last pieces must be exactly 16kiB; the last piece must match the remaining bytes.
		if len(metadataPiece) != expectedLen {
			return nil, fmt.Errorf(
				"metadata piece %d has invalid length %d (expected %d)",
				piece,
				len(metadataPiece),
				expectedLen,
			)
		}

		if metadataBytes == nil {
			metadataBytes = make([]byte, metadataSize)
		}

		copy(metadataBytes[start:start+expectedLen], metadataPiece)

		receivedPieces[piece] = true
		receivedCount++
	}

	return metadataBytes, nil
}

func readExMessage(r io.Reader, ignored *int) ([]byte, error) {
	for *ignored <= maxIgnoredMessages {
		rMessage, isExtended, err := readMessage(r)
		if err != nil {
			return nil, err
		}

		if isExtended && len(rMessage) >= 2 {
			return rMessage, nil
		}

		*ignored++
	}

	return nil, errors.New("too many non-extension messages")
}

// readUmMessage returns an ut_metadata extension message, sans the first 4 bytes indicating its
// length.
//
// It will IGNORE all non-"ut_metadata extension" messages!
func readUmMessage(r io.Reader, ignored *int) ([]byte, error) {
	for *ignored <= maxIgnoredMessages {
		rExMessage, err := readExMessage(r, ignored)
		if err != nil {
			return nil, err
		}

		if rExMessage[1] == 0x01 {
			return rExMessage, nil
		}

		*ignored++
	}

	return nil, errors.New("too many non-ut_metadata extension messages")
}

// readMessage returns an extension BitTorrent message, sans the first 4 bytes indicating its length.
// Non-extension messages are discarded without allocating their payload in memory.
func readMessage(r io.Reader) ([]byte, bool, error) {
	var lengthBytes [4]byte
	if _, err := io.ReadFull(r, lengthBytes[:]); err != nil {
		return nil, false, err
	}

	length := uint(binary.BigEndian.Uint32(lengthBytes[:]))
	if length == 0 {
		return nil, false, nil
	}

	if length > maxMetadataSize {
		return nil, false, errors.New("message is longer than max allowed metadata size")
	}

	var msgID [1]byte
	if _, err := io.ReadFull(r, msgID[:]); err != nil {
		return nil, false, err
	}

	if msgID[0] != byte(peer_protocol.Extended) {
		if length > 1 {
			if _, err := io.CopyN(io.Discard, r, int64(length-1)); err != nil {
				return nil, false, err
			}
		}

		return nil, false, nil
	}

	if length > maxExtensionMessageSize {
		return nil, false, errors.New("extension message exceeds maximum allowed size")
	}

	messageBytes := make([]byte, length)
	messageBytes[0] = msgID[0]

	if length > 1 {
		if _, err := io.ReadFull(r, messageBytes[1:]); err != nil {
			return nil, false, err
		}
	}

	return messageBytes, true, nil
}
