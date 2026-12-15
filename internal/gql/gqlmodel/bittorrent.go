package gqlmodel

import (
	"context"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bittorrent"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

type BittorrentQuery struct {
	Bittorrent bittorrent.Service
}

type BittorrentMutation struct {
	Bittorrent bittorrent.Service
}

type BittorrentClientInfo struct {
	ID              string
	Name            string
	Enabled         bool
	Configured      bool
	URL             string
	DefaultCategory string
	DefaultSavePath string
	DefaultPaused   bool
}

type BittorrentSendItemResult struct {
	InfoHash protocol.ID
	OK       bool
	Error    *string
}

type BittorrentSendResult struct {
	Client string
	Sent   int
	Failed int
	Items  []BittorrentSendItemResult
}

type BittorrentTestResult struct {
	OK      bool
	Version string
	Error   *string
}

func (q BittorrentQuery) Clients(_ context.Context) ([]BittorrentClientInfo, error) {
	raw := q.Bittorrent.Clients()
	out := make([]BittorrentClientInfo, 0, len(raw))

	for _, c := range raw {
		out = append(out, BittorrentClientInfo(c))
	}

	return out, nil
}

func (m BittorrentMutation) SendTorrents(
	ctx context.Context,
	input gen.BittorrentSendInput,
) (BittorrentSendResult, error) {
	req := bittorrent.SendInput{
		ClientID:   input.ClientID,
		InfoHashes: input.InfoHashes,
	}

	if v, ok := input.Category.ValueOK(); ok && v != nil {
		req.Category = *v
	}

	if v, ok := input.SavePath.ValueOK(); ok && v != nil {
		req.SavePath = *v
	}

	if v, ok := input.Paused.ValueOK(); ok && v != nil {
		req.Paused = v
	}

	res, err := m.Bittorrent.SendTorrents(ctx, req)
	if err != nil {
		return BittorrentSendResult{}, err
	}

	items := make([]BittorrentSendItemResult, 0, len(res.Items))

	for _, item := range res.Items {
		var errStr *string

		if item.Error != "" {
			s := item.Error
			errStr = &s
		}

		items = append(items, BittorrentSendItemResult{
			InfoHash: item.InfoHash,
			OK:       item.OK,
			Error:    errStr,
		})
	}

	return BittorrentSendResult{
		Client: res.Client,
		Sent:   res.Sent,
		Failed: res.Failed,
		Items:  items,
	}, nil
}

func (m BittorrentMutation) TestClient(ctx context.Context, clientID string) (BittorrentTestResult, error) {
	res, err := m.Bittorrent.TestClient(ctx, clientID)
	if err != nil {
		return BittorrentTestResult{}, err
	}

	var errStr *string

	if res.Error != "" {
		s := res.Error
		errStr = &s
	}

	return BittorrentTestResult{
		OK:      res.OK,
		Version: res.Version,
		Error:   errStr,
	}, nil
}
