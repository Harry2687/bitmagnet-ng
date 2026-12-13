package bittorrent

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	ClientIDQBittorrent  = "qbittorrent"
	ClientIDTransmission = "transmission"
	maxResponseBytes     = 1 << 20
	maxHTTPRedirects     = 5
)

var (
	ErrClientNotFound    = errors.New("bittorrent client not found")
	ErrClientNotEnabled  = errors.New("bittorrent client is not enabled or configured")
	ErrEmptyTorrentBatch = errors.New("at least one torrent infoHash is required")
)

// AddRequest carries parameters for adding a magnet URI to a BitTorrent client.
type AddRequest struct {
	MagnetURI string
	Category  string
	SavePath  string
	Paused    *bool
}

// ClientInfo describes a configured BitTorrent client without exposing credentials.
type ClientInfo struct {
	ID              string
	Name            string
	Enabled         bool
	Configured      bool
	URL             string
	DefaultCategory string
	DefaultSavePath string
	DefaultPaused   bool
}

// TestResult reports the result of testing connectivity to a BitTorrent client.
type TestResult struct {
	OK      bool
	Version string
	Error   string
}

// Client abstracts adding magnets and testing connectivity against a BitTorrent client.
type Client interface {
	Info() ClientInfo
	AddMagnet(ctx context.Context, req AddRequest) error
	TestConnection(ctx context.Context) TestResult
}

func validateClientURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid client URL: %w", err)
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("client URL scheme must be http or https, got %q", u.Scheme)
	}

	if u.Host == "" || strings.TrimSpace(u.Hostname()) == "" {
		return nil, errors.New("client URL must specify a host")
	}

	return u, nil
}
