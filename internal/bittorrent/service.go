package bittorrent

import (
	"context"
	"database/sql/driver"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

const maxSendBatchSize = 50

// SendItemResult reports the per-torrent outcome of sending magnets to a client.
type SendItemResult struct {
	InfoHash protocol.ID
	OK       bool
	Error    string
}

// SendResult summarizes a bulk or single send operation to a BitTorrent client.
type SendResult struct {
	Client string
	Sent   int
	Failed int
	Items  []SendItemResult
}

// SendInput configures a SendTorrents operation.
type SendInput struct {
	ClientID   string
	InfoHashes []protocol.ID
	Category   string
	SavePath   string
	Paused     *bool
}

// TorrentNameLookup resolves display names for torrent infoHashes when building magnet links.
type TorrentNameLookup interface {
	LookupTorrentNames(ctx context.Context, hashes []protocol.ID) (map[protocol.ID]string, error)
}

type daoNameLookup struct {
	dao *dao.Query
}

func (l daoNameLookup) LookupTorrentNames(
	ctx context.Context,
	hashes []protocol.ID,
) (map[protocol.ID]string, error) {
	if l.dao == nil || len(hashes) == 0 {
		return map[protocol.ID]string{}, nil
	}

	valuers := make([]driver.Valuer, 0, len(hashes))
	for _, h := range hashes {
		valuers = append(valuers, h)
	}

	rows, err := l.dao.Torrent.WithContext(ctx).
		Select(l.dao.Torrent.InfoHash, l.dao.Torrent.Name).
		Where(l.dao.Torrent.InfoHash.In(valuers...)).
		Find()
	if err != nil {
		return nil, err
	}

	names := make(map[protocol.ID]string, len(rows))
	for _, row := range rows {
		names[row.InfoHash] = row.Name
	}

	return names, nil
}

// Service manages configured BitTorrent download clients and sending torrents to them.
type Service interface {
	Clients() []ClientInfo
	TestClient(ctx context.Context, clientID string) (TestResult, error)
	SendTorrents(ctx context.Context, input SendInput) (SendResult, error)
}

type service struct {
	clients map[string]Client
	order   []string
	lookup  TorrentNameLookup
}

func NewService(cfg Config, lookup TorrentNameLookup, transport http.RoundTripper) Service {
	norm := cfg.normalized()
	qbt := newQBittorrentClient(norm.QBittorrent, norm.Timeout, transport)
	tr := newTransmissionClient(norm.Transmission, norm.Timeout, transport)

	return &service{
		clients: map[string]Client{
			ClientIDQBittorrent:  qbt,
			ClientIDTransmission: tr,
		},
		order:  []string{ClientIDQBittorrent, ClientIDTransmission},
		lookup: lookup,
	}
}

func (s *service) Clients() []ClientInfo {
	out := make([]ClientInfo, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.clients[id].Info())
	}

	return out
}

func (s *service) TestClient(ctx context.Context, clientID string) (TestResult, error) {
	client, ok := s.clients[strings.ToLower(strings.TrimSpace(clientID))]
	if !ok {
		return TestResult{}, ErrClientNotFound
	}

	return client.TestConnection(ctx), nil
}

func (s *service) SendTorrents(ctx context.Context, input SendInput) (SendResult, error) {
	clientID := strings.ToLower(strings.TrimSpace(input.ClientID))

	client, ok := s.clients[clientID]
	if !ok {
		return SendResult{}, ErrClientNotFound
	}

	info := client.Info()
	if !info.Enabled || !info.Configured {
		return SendResult{}, ErrClientNotEnabled
	}

	if len(input.InfoHashes) == 0 {
		return SendResult{}, ErrEmptyTorrentBatch
	}

	if len(input.InfoHashes) > maxSendBatchSize {
		return SendResult{}, fmt.Errorf("at most %d torrents may be sent at once", maxSendBatchSize)
	}

	names := map[protocol.ID]string{}

	if s.lookup != nil {
		if resolved, err := s.lookup.LookupTorrentNames(ctx, input.InfoHashes); err == nil {
			names = resolved
		}
	}

	res := SendResult{
		Client: clientID,
		Items:  make([]SendItemResult, 0, len(input.InfoHashes)),
	}

	for _, hash := range input.InfoHashes {
		magnetURI := buildMagnetURI(hash, names[hash])

		err := client.AddMagnet(ctx, AddRequest{
			MagnetURI: magnetURI,
			Category:  input.Category,
			SavePath:  input.SavePath,
			Paused:    input.Paused,
		})
		if err != nil {
			res.Failed++
			res.Items = append(res.Items, SendItemResult{
				InfoHash: hash,
				OK:       false,
				Error:    err.Error(),
			})

			continue
		}

		res.Sent++
		res.Items = append(res.Items, SendItemResult{
			InfoHash: hash,
			OK:       true,
		})
	}

	return res, nil
}

func buildMagnetURI(infoHash protocol.ID, name string) string {
	base := "magnet:?xt=urn:btih:" + infoHash.String()
	trimmed := strings.TrimSpace(name)

	if trimmed == "" {
		return base
	}

	return base + "&dn=" + url.QueryEscape(trimmed)
}
