package ktable

import (
	"errors"
	"net/netip"
	"time"
)

const (
	maxPeersPerHash = 100
	hashTTL         = 30 * time.Minute
)

var errHashExpired = errors.New("hash expired")

type hashKeyspace struct {
	keyspace[[]HashPeer, HashOption, Hash, *hash]
}

func (k *hashKeyspace) pruneExpired(now time.Time, maxToDrop int) {
	if len(k.items) == 0 || maxToDrop <= 0 {
		return
	}

	cutoff := now.Add(-hashTTL)
	dropped := 0

	for id, h := range k.items {
		if h.updatedAt.Before(cutoff) {
			k.drop(id, errHashExpired)

			dropped++
			if dropped >= maxToDrop {
				break
			}
		}
	}
}

type Hash interface {
	keyspaceItem
	Peers() []HashPeer
	Dropped() bool
}

type hashPeerEntry struct {
	peer    HashPeer
	addedAt time.Time
}

type hashSnapshot struct {
	id      ID
	peers   []HashPeer
	dropped bool
}

func (h hashSnapshot) ID() ID {
	return h.id
}

func (h hashSnapshot) Peers() []HashPeer {
	out := make([]HashPeer, len(h.peers))
	copy(out, h.peers)

	return out
}

func (h hashSnapshot) Dropped() bool {
	return h.dropped
}

type hash struct {
	id            ID
	peers         map[string]hashPeerEntry
	discoveredAt  time.Time
	updatedAt     time.Time
	droppedReason error
	reverseMap    *reverseMap
}

type HashPeer struct {
	Addr netip.AddrPort
}

type DiscoveredHash struct {
	InfoHash ID
	Peer     netip.AddrPort
	Node     netip.AddrPort
}

type HashOption interface {
	apply(*hash)
}

var _ keyspaceItemPrivate[[]HashPeer, HashOption, Hash] = (*hash)(nil)

func (h *hash) update(peers []HashPeer) {
	now := time.Now()
	h.updatedAt = now

	for _, p := range peers {
		key := p.Addr.Addr().Unmap().String()
		if _, exists := h.peers[key]; !exists && len(h.peers) >= maxPeersPerHash {
			h.evictOldestPeer()
		}

		h.peers[key] = hashPeerEntry{
			peer:    p,
			addedAt: now,
		}
		h.reverseMap.putAddrHashes(p.Addr.Addr(), h.id)
	}
}

func (h *hash) evictOldestPeer() {
	var (
		oldestKey  string
		oldestAddr netip.Addr
		oldestTime time.Time
		found      bool
	)

	for k, entry := range h.peers {
		if !found || entry.addedAt.Before(oldestTime) {
			oldestKey = k
			oldestAddr = entry.peer.Addr.Addr()
			oldestTime = entry.addedAt
			found = true
		}
	}

	if found {
		delete(h.peers, oldestKey)
		h.reverseMap.dropHashForAddrs(h.id, oldestAddr)
	}
}

func (h *hash) apply(option HashOption) {
	option.apply(h)
}

func (h *hash) drop(reason error) {
	h.droppedReason = reason
	addrs := make([]netip.Addr, 0, len(h.peers))

	for _, entry := range h.peers {
		addrs = append(addrs, entry.peer.Addr.Addr())
	}

	h.reverseMap.dropHashForAddrs(h.id, addrs...)
}

func (h *hash) public() Hash {
	peers := make([]HashPeer, 0, len(h.peers))
	for _, entry := range h.peers {
		peers = append(peers, entry.peer)
	}

	return hashSnapshot{
		id:      h.id,
		peers:   peers,
		dropped: h.droppedReason != nil,
	}
}

func (h *hash) hasPeers() bool {
	return len(h.peers) > 0
}

func (h *hash) ID() ID {
	return h.id
}

func (h *hash) Peers() []HashPeer {
	peers := make([]HashPeer, 0, len(h.peers))
	for _, entry := range h.peers {
		peers = append(peers, entry.peer)
	}

	return peers
}

func (h *hash) Dropped() bool {
	return h.droppedReason != nil
}
