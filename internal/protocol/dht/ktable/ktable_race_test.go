package ktable

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKTableSnapshotsAndReverseMapBounds(t *testing.T) {
	t.Parallel()

	t.Run("concurrent GetHashOrClosestNodes and PutHash do not race", func(t *testing.T) {
		t.Parallel()

		tbl := New(Params{NodeID: protocol.ID{0x01}}).Table
		hashID := protocol.ID{0xAB}
		tbl.PutHash(hashID, []HashPeer{{Addr: netip.MustParseAddrPort("198.51.100.1:6881")}})

		var wg sync.WaitGroup

		for w := range 4 {
			wg.Add(1)

			go func(worker int) {
				defer wg.Done()

				for i := range 100 {
					ip := netip.AddrFrom4([4]byte{198, 51, byte(worker), byte(i % 250)})
					tbl.PutHash(hashID, []HashPeer{{Addr: netip.AddrPortFrom(ip, 6881)}})
				}
			}(w)
		}

		for range 4 {
			wg.Add(1)

			go func() {
				defer wg.Done()

				for range 100 {
					res := tbl.GetHashOrClosestNodes(hashID)
					if res.Found {
						assert.NotEmpty(t, res.Hash.Peers())
					}
				}
			}()
		}

		wg.Wait()
	})

	t.Run("caps peers per hash and cleans reverseMap on drop", func(t *testing.T) {
		t.Parallel()

		res := New(Params{NodeID: protocol.ID{0x01}})
		tbl := res.Table.(*table)
		hashID := protocol.ID{0xAA}

		peers := make([]HashPeer, 0, maxPeersPerHash+25)

		for i := range maxPeersPerHash + 25 {
			ip := netip.AddrFrom4([4]byte{203, 0, byte(i / 250), byte(i%250 + 1)})
			peers = append(peers, HashPeer{Addr: netip.AddrPortFrom(ip, 6881)})
		}

		tbl.PutHash(hashID, peers)

		got := tbl.GetHashOrClosestNodes(hashID)
		require.True(t, got.Found)
		assert.Len(t, got.Hash.Peers(), maxPeersPerHash)
		assert.Equal(t, maxPeersPerHash, tbl.addrs.len())

		// New node is immediately tracked in reverseMap and preserved if hash also references the IP.
		sharedAddr := netip.MustParseAddrPort("203.0.0.10:6881")
		nodeID := protocol.ID{0x22}
		tbl.PutNode(nodeID, sharedAddr)
		assert.Empty(t, tbl.FilterKnownAddrs([]netip.Addr{sharedAddr.Addr()}))

		tbl.DropNode(nodeID, nil)
		// Reverse map keeps entry while hash still references that IP, but peerID is cleared.
		_, hasPeer := tbl.addrs.getPeerIDForAddr(sharedAddr.Addr())
		assert.False(t, hasPeer)

		// Dropping expired hashes cleans remaining reverseMap entries.
		tbl.mutex.Lock()
		tbl.hashes.items[hashID].updatedAt = time.Now().Add(-2 * hashTTL)
		tbl.hashes.pruneExpired(time.Now(), 10)
		tbl.mutex.Unlock()

		assert.Equal(t, 0, tbl.addrs.len())
	})
}
