//go:build windows

package server

import (
	"errors"
	"fmt"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureSocketFD(fd uintptr, isIPv6 bool) error {
	if isIPv6 {
		if err := windows.SetsockoptInt(
			windows.Handle(fd),
			windows.IPPROTO_IPV6,
			windows.IPV6_V6ONLY,
			0,
		); err != nil {
			return fmt.Errorf("error enabling dual-stack socket: %w", err)
		}
	}

	_ = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_RCVBUF, defaultSocketBufferBytes)
	_ = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_SNDBUF, defaultSocketBufferBytes)

	return nil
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
			windows.WSAETIMEDOUT,
			windows.WSAEMSGSIZE:
			return true
		}
	}

	return false
}
