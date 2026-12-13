package bittorrent

import (
	"strings"
	"time"
)

const defaultClientTimeout = 15 * time.Second

// QBittorrentConfig configures direct qBittorrent WebUI API v2 integration via YAML/env.
type QBittorrentConfig struct {
	Enabled  bool
	URL      string
	Username string
	Password string
	Category string
	SavePath string
	Paused   bool
}

// TransmissionConfig configures direct Transmission RPC integration via YAML/env.
type TransmissionConfig struct {
	Enabled     bool
	URL         string
	Username    string
	Password    string
	DownloadDir string
	Paused      bool
}

// Config configures optional BitTorrent download client integrations.
type Config struct {
	Timeout      time.Duration
	QBittorrent  QBittorrentConfig `config:"qbittorrent,q_bittorrent"`
	Transmission TransmissionConfig
}

func NewDefaultConfig() Config {
	return Config{
		Timeout: defaultClientTimeout,
	}
}

func (c Config) normalized() Config {
	if c.Timeout <= 0 {
		c.Timeout = defaultClientTimeout
	}

	c.QBittorrent.URL = strings.TrimRight(strings.TrimSpace(c.QBittorrent.URL), "/")
	c.QBittorrent.Username = strings.TrimSpace(c.QBittorrent.Username)
	c.QBittorrent.Category = strings.TrimSpace(c.QBittorrent.Category)
	c.QBittorrent.SavePath = strings.TrimSpace(c.QBittorrent.SavePath)

	c.Transmission.URL = strings.TrimRight(strings.TrimSpace(c.Transmission.URL), "/")
	c.Transmission.Username = strings.TrimSpace(c.Transmission.Username)
	c.Transmission.DownloadDir = strings.TrimSpace(c.Transmission.DownloadDir)

	return c
}
