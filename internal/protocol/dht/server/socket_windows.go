package server

import (
	"errors"
	"fmt"
	"net/netip"
	"syscall"

	"golang.org/x/sys/windows"
)

type socket struct {
	fd     windows.Handle
	isIPv6 bool
}

func newSocket(isIPv6 bool) (Socket, error) {
	domain := windows.AF_INET
	if isIPv6 {
		domain = windows.AF_INET6
	}

	fd, sockErr := windows.Socket(domain, windows.SOCK_DGRAM, 0)
	if sockErr != nil {
		return nil, fmt.Errorf("error creating socket: %w", sockErr)
	}

	if isIPv6 {
		if optErr := windows.SetsockoptInt(fd, windows.IPPROTO_IPV6, windows.IPV6_V6ONLY, 0); optErr != nil {
			_ = windows.Close(fd)
			return nil, fmt.Errorf("error enabling dual-stack socket: %w", optErr)
		}
	}

	return &socket{
		fd:     fd,
		isIPv6: isIPv6,
	}, nil
}

func (s *socket) Open(localAddr netip.AddrPort) error {
	sAddr, addrErr := addrPortToSockaddr(localAddr, s.isIPv6)
	if addrErr != nil {
		return addrErr
	}

	return windows.Bind(s.fd, sAddr)
}

func (s *socket) Close() error {
	return windows.Close(s.fd)
}

func (s *socket) Send(remoteAddr netip.AddrPort, data []byte) error {
	sAddr, addrErr := addrPortToSockaddr(remoteAddr, s.isIPv6)
	if addrErr != nil {
		return addrErr
	}

	return windows.Sendto(s.fd, data, 0, sAddr)
}

func (s *socket) Receive(data []byte) (int, netip.AddrPort, error) {
	n, sAddr, recvErr := windows.Recvfrom(s.fd, data, 0)
	if recvErr != nil {
		if ignoreReadFromError(recvErr) {
			return 0, netip.AddrPort{}, nil
		}

		return n, netip.AddrPort{}, recvErr
	}

	addr, addrErr := sockaddrToAddrPort(sAddr)
	if addrErr != nil {
		return n, netip.AddrPort{}, addrErr
	}

	return n, addr, nil
}

// see https://github.com/bitmagnet-io/bitmagnet/pull/203 and https://github.com/anacrolix/dht/issues/16
func ignoreReadFromError(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case
			windows.WSAENETRESET,
			windows.WSAECONNRESET,
			windows.WSAECONNABORTED,
			windows.WSAECONNREFUSED,
			windows.WSAENETUNREACH,
			windows.WSAETIMEDOUT:
			return true
		}
	}

	return false
}

func addrPortToSockaddr(addr netip.AddrPort, isIPv6 bool) (windows.Sockaddr, error) {
	ip := addr.Addr().Unmap()
	if !ip.IsValid() {
		return nil, errors.New("invalid address")
	}

	if isIPv6 {
		return &windows.SockaddrInet6{
			Addr: ip.As16(),
			Port: int(addr.Port()),
		}, nil
	}

	if ip.Is4() {
		return &windows.SockaddrInet4{
			Addr: ip.As4(),
			Port: int(addr.Port()),
		}, nil
	}

	return nil, errors.New("cannot use IPv6 address on IPv4 socket")
}

func sockaddrToAddrPort(addr windows.Sockaddr) (netip.AddrPort, error) {
	switch addr := addr.(type) {
	case *windows.SockaddrInet4:
		return netip.AddrPortFrom(netip.AddrFrom4(addr.Addr), uint16(addr.Port)), nil
	case *windows.SockaddrInet6:
		return netip.AddrPortFrom(netip.AddrFrom16(addr.Addr).Unmap(), uint16(addr.Port)), nil
	default:
		return netip.AddrPort{}, fmt.Errorf("unsupported sockaddr type: %T", addr)
	}
}
