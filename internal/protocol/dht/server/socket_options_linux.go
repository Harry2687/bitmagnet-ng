//go:build linux

package server

import (
	"errors"
	"fmt"
	"syscall"

	"golang.org/x/sys/unix"
)

func configureSocketFD(fd uintptr, isIPv6 bool) error {
	if isIPv6 {
		if err := unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 0); err != nil {
			return fmt.Errorf("error enabling dual-stack socket: %w", err)
		}
	}

	if err := unix.SetsockoptInt(
		int(fd),
		unix.SOL_SOCKET,
		unix.SO_RCVBUFFORCE,
		defaultSocketBufferBytes,
	); err != nil {
		_ = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RCVBUF, defaultSocketBufferBytes)
	}

	if err := unix.SetsockoptInt(
		int(fd),
		unix.SOL_SOCKET,
		unix.SO_SNDBUFFORCE,
		defaultSocketBufferBytes,
	); err != nil {
		_ = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_SNDBUF, defaultSocketBufferBytes)
	}

	return nil
}

func ignoreReadFromError(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case
			unix.EINTR,
			unix.EAGAIN,
			unix.ECONNREFUSED,
			unix.ECONNRESET,
			unix.EHOSTUNREACH,
			unix.EHOSTDOWN,
			unix.ENETUNREACH,
			unix.ENOBUFS,
			unix.EMSGSIZE,
			unix.ETIMEDOUT,
			unix.EPERM,
			unix.EACCES,
			unix.ENOMEM:
			return true
		}
	}

	return false
}
