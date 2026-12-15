package client

import (
	"context"
	"errors"
	"net/netip"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/server"
)

type serverAdapter struct {
	nodeID protocol.ID
	server server.Server
	want   []dht.Want
}

func (a serverAdapter) Ping(ctx context.Context, addr netip.AddrPort) (PingResult, error) {
	res, err := a.server.Query(ctx, addr, dht.QPing, dht.MsgArgs{ID: a.nodeID})
	if err != nil {
		return PingResult{}, err
	}

	return PingResult{ID: res.Msg.R.ID}, nil
}

func (a serverAdapter) FindNode(
	ctx context.Context,
	addr netip.AddrPort,
	target protocol.ID,
) (FindNodeResult, error) {
	res, err := a.server.Query(ctx, addr, dht.QFindNode, dht.MsgArgs{
		ID:     a.nodeID,
		Target: target,
		Want:   a.want,
	})
	if err != nil {
		return FindNodeResult{}, err
	}

	return FindNodeResult{
		ID:    res.Msg.R.ID,
		Nodes: extractNodes(res.Msg),
	}, nil
}

func (a serverAdapter) GetPeers(
	ctx context.Context,
	addr netip.AddrPort,
	infoHash protocol.ID,
) (GetPeersResult, error) {
	res, err := a.server.Query(ctx, addr, dht.QGetPeers, dht.MsgArgs{
		ID:       a.nodeID,
		InfoHash: infoHash,
		Want:     a.want,
	})
	if err != nil {
		return GetPeersResult{}, err
	}

	return GetPeersResult{
		ID:     res.Msg.R.ID,
		Values: extractValues(res.Msg),
		Nodes:  extractNodes(res.Msg),
	}, nil
}

func (a serverAdapter) GetPeersScrape(
	ctx context.Context,
	addr netip.AddrPort,
	infoHash protocol.ID,
) (GetPeersScrapeResult, error) {
	res, err := a.server.Query(ctx, addr, dht.QGetPeers, dht.MsgArgs{
		ID:       a.nodeID,
		InfoHash: infoHash,
		Scrape:   1,
		Want:     a.want,
	})
	if err != nil {
		return GetPeersScrapeResult{}, err
	}

	if res.Msg.R.BFpe == nil || res.Msg.R.BFsd == nil {
		return GetPeersScrapeResult{}, errors.New("missing bloom filter in scrape response")
	}

	return GetPeersScrapeResult{
		ID:        res.Msg.R.ID,
		Values:    extractValues(res.Msg),
		Nodes:     extractNodes(res.Msg),
		BfPeers:   *res.Msg.R.BFpe.ToBloomFilter(),
		BfSeeders: *res.Msg.R.BFsd.ToBloomFilter(),
	}, nil
}

func (a serverAdapter) SampleInfoHashes(
	ctx context.Context,
	addr netip.AddrPort,
	target protocol.ID,
) (SampleInfoHashesResult, error) {
	res, err := a.server.Query(ctx, addr, dht.QSampleInfohashes, dht.MsgArgs{
		ID:     a.nodeID,
		Target: target,
		Want:   a.want,
	})
	if err != nil {
		return SampleInfoHashesResult{}, err
	}

	var samples []protocol.ID
	if res.Msg.R.Samples != nil {
		samples = make([]protocol.ID, 0, len(*res.Msg.R.Samples))
		for _, s := range *res.Msg.R.Samples {
			samples = append(samples, s)
		}
	}

	totalNum := 0
	interval := 0

	if res.Msg.R.Num != nil {
		totalNum = int(*res.Msg.R.Num)
	}

	if res.Msg.R.Interval != nil {
		interval = int(*res.Msg.R.Interval)
	}

	return SampleInfoHashesResult{
		ID:       res.Msg.R.ID,
		Samples:  samples,
		Nodes:    extractNodes(res.Msg),
		Num:      totalNum,
		Interval: interval,
	}, nil
}

func extractNodes(msg dht.Msg) []NodeInfo {
	total := len(msg.R.Nodes) + len(msg.R.Nodes6)
	if total == 0 {
		return nil
	}

	nodes := make([]NodeInfo, 0, total)

	for _, n := range msg.R.Nodes {
		ap := n.Addr.ToAddrPort()
		if !ap.IsValid() || ap.Port() == 0 {
			continue
		}

		nodes = append(nodes, NodeInfo{ID: n.ID, Addr: ap})
	}

	for _, n6 := range msg.R.Nodes6 {
		ap := n6.Addr.ToAddrPort()
		if !ap.IsValid() || ap.Port() == 0 {
			continue
		}

		nodes = append(nodes, NodeInfo{ID: n6.ID, Addr: ap})
	}

	if len(nodes) == 0 {
		return nil
	}

	return nodes
}

func extractValues(msg dht.Msg) []netip.AddrPort {
	if len(msg.R.Values) == 0 {
		return nil
	}

	values := make([]netip.AddrPort, 0, len(msg.R.Values))

	for _, v := range msg.R.Values {
		ap := v.ToAddrPort()
		if !ap.IsValid() || ap.Port() == 0 {
			continue
		}

		values = append(values, ap)
	}

	if len(values) == 0 {
		return nil
	}

	return values
}
