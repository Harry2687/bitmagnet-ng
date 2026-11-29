//go:build !windows

package server

import (
	"errors"
	"fmt"
	"net/netip"
	"syscall"

	"golang.org/x/sys/unix"
)

func newSocket(isIPv6 bool) (Socket, error) {
	domain := unix.AF_INET
	if isIPv6 {
		domain = unix.AF_INET6
	}

	fd, sockErr := unix.Socket(domain, unix.SOCK_DGRAM, 0)
	if sockErr != nil {
		return nil, fmt.Errorf("error creating socket: %w", sockErr)
	}

	if isIPv6 {
		if optErr := unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 0); optErr != nil {
			_ = unix.Close(fd)
			return nil, fmt.Errorf("error enabling dual-stack socket: %w", optErr)
		}
	}

	return &socket{
		fd:     fd,
		isIPv6: isIPv6,
	}, nil
}

type socket struct {
	fd     int
	isIPv6 bool
}

func (s *socket) Open(localAddr netip.AddrPort) error {
	sAddr, addrErr := addrPortToSockaddr(localAddr, s.isIPv6)
	if addrErr != nil {
		return addrErr
	}

	return unix.Bind(s.fd, sAddr)
}

func (s *socket) Close() error {
	return unix.Close(s.fd)
}

func (s *socket) Send(remoteAddr netip.AddrPort, data []byte) error {
	sAddr, addrErr := addrPortToSockaddr(remoteAddr, s.isIPv6)
	if addrErr != nil {
		return addrErr
	}

	return unix.Sendto(s.fd, data, 0, sAddr)
}

func (s *socket) Receive(data []byte) (int, netip.AddrPort, error) {
	n, sAddr, recvErr := unix.Recvfrom(s.fd, data, 0)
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

func ignoreReadFromError(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case
			unix.EINTR,
			unix.EAGAIN,
			unix.ECONNREFUSED,
			unix.EHOSTUNREACH,
			unix.ENETUNREACH,
			unix.ENOBUFS:
			return true
		}
	}

	return false
}

func addrPortToSockaddr(addr netip.AddrPort, isIPv6 bool) (unix.Sockaddr, error) {
	// Unmap IPv4-in-IPv6 addresses (e.g. ::ffff:1.2.3.4 -> 1.2.3.4).
	ip := addr.Addr().Unmap()
	if !ip.IsValid() {
		return nil, errors.New("invalid address")
	}

	if isIPv6 {
		// Dual-stack AF_INET6 sockets require IPv4 destinations as IPv4-mapped IPv6 addresses.
		return &unix.SockaddrInet6{
			Addr: ip.As16(),
			Port: int(addr.Port()),
		}, nil
	}

	if ip.Is4() {
		return &unix.SockaddrInet4{
			Addr: ip.As4(),
			Port: int(addr.Port()),
		}, nil
	}

	return nil, errors.New("cannot use IPv6 address on IPv4 socket")
}

func sockaddrToAddrPort(addr unix.Sockaddr) (netip.AddrPort, error) {
	switch addr := addr.(type) {
	case *unix.SockaddrInet4:
		return netip.AddrPortFrom(netip.AddrFrom4(addr.Addr), uint16(addr.Port)), nil
	case *unix.SockaddrInet6:
		return netip.AddrPortFrom(netip.AddrFrom16(addr.Addr).Unmap(), uint16(addr.Port)), nil
	default:
		return netip.AddrPort{}, fmt.Errorf("unsupported sockaddr type: %T", addr)
	}
}
