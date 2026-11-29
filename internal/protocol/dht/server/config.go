package server

import (
	"net/netip"
	"time"
)

type Config struct {
	Addr         string
	Port         uint16
	QueryTimeout time.Duration
}

func NewDefaultConfig() Config {
	return Config{
		Addr:         "0.0.0.0",
		Port:         3334,
		QueryTimeout: time.Second * 4,
	}
}

func (c Config) ListenAddr() (netip.Addr, error) {
	if c.Addr == "" {
		return netip.IPv4Unspecified(), nil
	}

	addr, err := netip.ParseAddr(c.Addr)
	if err != nil {
		return netip.Addr{}, err
	}

	return addr.Unmap(), nil
}
