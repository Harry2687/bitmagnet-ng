package server

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"syscall"
)

const (
	defaultSocketBufferBytes = 8 * 1024 * 1024
)

type socket struct {
	mu     sync.Mutex
	conn   *net.UDPConn
	isIPv6 bool
	closed bool
}

func newSocket(isIPv6 bool) (Socket, error) {
	return &socket{
		isIPv6: isIPv6,
	}, nil
}

func (s *socket) Open(localAddr netip.AddrPort) error {
	ip := localAddr.Addr().Unmap()
	if !ip.IsValid() {
		return errors.New("invalid local address")
	}

	network := "udp4"
	if s.isIPv6 {
		network = "udp6"
		ip = netip.AddrFrom16(ip.As16())
	} else if ip.Is6() {
		return errors.New("cannot bind IPv6 address on IPv4 socket")
	}

	bindAddr := netip.AddrPortFrom(ip, localAddr.Port())

	lc := net.ListenConfig{
		Control: func(_, _ string, c syscall.RawConn) error {
			var controlErr error
			if err := c.Control(func(fd uintptr) {
				controlErr = configureSocketFD(fd, s.isIPv6)
			}); err != nil {
				return err
			}

			return controlErr
		},
	}

	pc, err := lc.ListenPacket(context.Background(), network, bindAddr.String())
	if err != nil {
		return err
	}

	udpConn, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return errors.New("expected *net.UDPConn from ListenPacket")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		_ = udpConn.Close()
		return net.ErrClosed
	}

	s.conn = udpConn

	return nil
}

func (s *socket) Close() error {
	s.mu.Lock()
	s.closed = true
	conn := s.conn
	s.conn = nil
	s.mu.Unlock()

	if conn == nil {
		return nil
	}

	return conn.Close()
}

func (s *socket) Send(remoteAddr netip.AddrPort, data []byte) error {
	target, err := normalizeSendAddr(remoteAddr, s.isIPv6)
	if err != nil {
		return err
	}

	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()

	if conn == nil {
		return net.ErrClosed
	}

	_, err = conn.WriteToUDPAddrPort(data, target)

	return err
}

func (s *socket) Receive(data []byte) (int, netip.AddrPort, error) {
	s.mu.Lock()
	conn := s.conn
	s.mu.Unlock()

	if conn == nil {
		return 0, netip.AddrPort{}, net.ErrClosed
	}

	n, addr, err := conn.ReadFromUDPAddrPort(data)
	if err != nil {
		if ignoreReadFromError(err) {
			return 0, netip.AddrPort{}, nil
		}

		return n, netip.AddrPort{}, err
	}

	return n, canonicalAddrPort(addr), nil
}

func normalizeSendAddr(addr netip.AddrPort, isIPv6 bool) (netip.AddrPort, error) {
	if !addr.IsValid() || addr.Port() == 0 {
		return netip.AddrPort{}, errors.New("invalid address")
	}

	ip := addr.Addr().Unmap()
	if !ip.IsValid() {
		return netip.AddrPort{}, errors.New("invalid address")
	}

	if isIPv6 {
		if ip.Is4() {
			ip = netip.AddrFrom16(ip.As16())
		}

		return netip.AddrPortFrom(ip, addr.Port()), nil
	}

	if ip.Is6() {
		return netip.AddrPort{}, errors.New("cannot use IPv6 address on IPv4 socket")
	}

	return netip.AddrPortFrom(ip, addr.Port()), nil
}
