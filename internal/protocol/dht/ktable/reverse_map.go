package ktable

import (
	"net/netip"
)

type reverseMap struct {
	addrs map[string]*infoForAddr
}

type infoForAddr struct {
	peerID ID
	hashes map[ID]struct{}
}

func newInfoForAddr(peerID ID, hashes ...ID) *infoForAddr {
	info := infoForAddr{
		peerID: peerID,
		hashes: make(map[ID]struct{}, len(hashes)),
	}
	info.addHashes(hashes...)

	return &info
}

func (i *infoForAddr) addHashes(hashes ...ID) {
	for _, h := range hashes {
		i.hashes[h] = struct{}{}
	}
}

func (i *infoForAddr) dropHashes(hashes ...ID) {
	for _, h := range hashes {
		delete(i.hashes, h)
	}
}

func (i *infoForAddr) isEmpty() bool {
	return i.peerID.IsZero() && len(i.hashes) == 0
}

func (m *reverseMap) putAddrPeerID(addr netip.Addr, id ID) {
	str := addr.Unmap().String()
	if info, ok := m.addrs[str]; ok {
		info.peerID = id
	} else {
		m.addrs[str] = newInfoForAddr(id)
	}
}

func (m *reverseMap) putAddrHashes(addr netip.Addr, hashes ...ID) {
	str := addr.Unmap().String()
	if info, ok := m.addrs[str]; ok {
		info.addHashes(hashes...)
	} else {
		m.addrs[str] = newInfoForAddr(ID{}, hashes...)
	}
}

func (m *reverseMap) getPeerIDForAddr(addr netip.Addr) (ID, bool) {
	info, ok := m.addrs[addr.Unmap().String()]
	if ok && !info.peerID.IsZero() {
		return info.peerID, ok
	}

	return ID{}, false
}

func (m *reverseMap) dropPeerID(addr netip.Addr) bool {
	str := addr.Unmap().String()

	info, ok := m.addrs[str]
	if !ok {
		return false
	}

	hadPeer := !info.peerID.IsZero()
	info.peerID = ID{}

	if info.isEmpty() {
		delete(m.addrs, str)
	}

	return hadPeer
}

func (m *reverseMap) dropHashForAddrs(hash ID, addrs ...netip.Addr) {
	for _, addr := range addrs {
		str := addr.Unmap().String()
		if info, ok := m.addrs[str]; ok {
			info.dropHashes(hash)

			if info.isEmpty() {
				delete(m.addrs, str)
			}
		}
	}
}

func (m *reverseMap) len() int {
	return len(m.addrs)
}
