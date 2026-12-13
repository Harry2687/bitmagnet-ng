package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/bitmagnet-io/bitmagnet/internal/lazy"
	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht/client"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/dht/ktable"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/metainfo"
	"github.com/bitmagnet-io/bitmagnet/internal/protocol/metainfo/metainforequester"
	"github.com/bitmagnet-io/bitmagnet/internal/queue/handler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type stubMetadataDHTClient struct {
	client.Client
	getPeersFn func(context.Context, netip.AddrPort, protocol.ID) (client.GetPeersResult, error)
}

func (s stubMetadataDHTClient) GetPeers(
	ctx context.Context,
	addr netip.AddrPort,
	infoHash protocol.ID,
) (client.GetPeersResult, error) {
	return s.getPeersFn(ctx, addr, infoHash)
}

type stubMetainfoRequester struct {
	requestFn func(context.Context, protocol.ID, netip.AddrPort) (metainforequester.Response, error)
}

func (s stubMetainfoRequester) Request(
	ctx context.Context,
	infoHash protocol.ID,
	addr netip.AddrPort,
) (metainforequester.Response, error) {
	return s.requestFn(ctx, infoHash, addr)
}

type stubBanningChecker struct {
	err error
}

func (s stubBanningChecker) Check(metainfo.Info) error {
	return s.err
}

func TestMetadataFetcher_DiscoversPeersAndPersists(t *testing.T) {
	t.Parallel()

	infoHash := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	nodeAddr := netip.MustParseAddrPort("198.51.100.1:6881")
	peerAddr := netip.MustParseAddrPort("203.0.113.5:51413")

	kt := ktable.New(ktable.Params{NodeID: protocol.MustParseID("1111111111111111111111111111111111111111")}).Table
	kt.BatchCommand(ktable.PutNode{
		ID:   protocol.MustParseID("2222222222222222222222222222222222222222"),
		Addr: nodeAddr,
	})

	var persisted model.Torrent

	var persistedBatch string

	fetcher := &metadataFetcher{
		kTable: kt,
		client: lazy.New(func() (client.Client, error) {
			return stubMetadataDHTClient{
				getPeersFn: func(_ context.Context, _ netip.AddrPort, _ protocol.ID) (client.GetPeersResult, error) {
					return client.GetPeersResult{
						Values: []netip.AddrPort{peerAddr},
					}, nil
				},
			}, nil
		}),
		metainfoRequester: stubMetainfoRequester{
			requestFn: func(
				_ context.Context,
				_ protocol.ID,
				addr netip.AddrPort,
			) (metainforequester.Response, error) {
				assert.Equal(t, peerAddr, addr)

				return metainforequester.Response{
					Info: metainfo.Info{
						Name:        "Example.Movie.2024.1080p.mkv",
						Length:      1500000000,
						PieceLength: 262144,
					},
				}, nil
			},
		},
		saveFilesThreshold: 100,
		logger:             zap.NewNop().Sugar(),
		persistFn: func(_ context.Context, tm model.Torrent, batchID string) error {
			persisted = tm
			persistedBatch = batchID

			return nil
		},
	}

	err := fetcher.FetchMetadata(
		context.Background(),
		FetchMetadataParams{InfoHash: infoHash, BatchID: "batch-1"},
		false,
	)
	require.NoError(t, err)
	assert.Equal(t, "Example.Movie.2024.1080p.mkv", persisted.Name)
	assert.Equal(t, uint(1500000000), persisted.Size)
	assert.Equal(t, model.FilesStatusSingle, persisted.FilesStatus)
	assert.Equal(t, "batch-1", persistedBatch)
}

func TestMetadataFetcher_FallbackOnFinalAttemptAndBanning(t *testing.T) {
	t.Parallel()

	infoHash := protocol.MustParseID("abcdefabcdefabcdefabcdefabcdefabcdefabcd")
	nodeAddr := netip.MustParseAddrPort("198.51.100.2:6881")
	peerAddr := netip.MustParseAddrPort("203.0.113.9:51413")

	kt := ktable.New(ktable.Params{NodeID: protocol.MustParseID("3333333333333333333333333333333333333333")}).Table
	kt.BatchCommand(ktable.PutNode{
		ID:   protocol.MustParseID("4444444444444444444444444444444444444444"),
		Addr: nodeAddr,
	})

	t.Run("final attempt triggers name-only fallback classify", func(t *testing.T) {
		t.Parallel()

		fallbackCalled := false
		fetcher := &metadataFetcher{
			kTable: kt,
			client: lazy.New(func() (client.Client, error) {
				return stubMetadataDHTClient{
					getPeersFn: func(
						_ context.Context,
						_ netip.AddrPort,
						_ protocol.ID,
					) (client.GetPeersResult, error) {
						return client.GetPeersResult{Values: []netip.AddrPort{peerAddr}}, nil
					},
				}, nil
			}),
			metainfoRequester: stubMetainfoRequester{
				requestFn: func(
					_ context.Context,
					_ protocol.ID,
					_ netip.AddrPort,
				) (metainforequester.Response, error) {
					return metainforequester.Response{}, errors.New("peer timeout")
				},
			},
			logger: zap.NewNop().Sugar(),
			fallbackClassifyFn: func(_ context.Context, ih protocol.ID, batchID string) error {
				fallbackCalled = true
				assert.Equal(t, infoHash, ih)
				assert.Equal(t, "batch-2", batchID)

				return nil
			},
		}

		err := fetcher.FetchMetadata(
			context.Background(),
			FetchMetadataParams{InfoHash: infoHash, BatchID: "batch-2"},
			true,
		)
		require.Error(t, err)
		assert.True(t, handler.IsTransient(err))
		assert.True(t, fallbackCalled)
	})

	t.Run("banned metadata is skipped without persisting", func(t *testing.T) {
		t.Parallel()

		persisted := false
		fetcher := &metadataFetcher{
			kTable: kt,
			client: lazy.New(func() (client.Client, error) {
				return stubMetadataDHTClient{
					getPeersFn: func(
						_ context.Context,
						_ netip.AddrPort,
						_ protocol.ID,
					) (client.GetPeersResult, error) {
						return client.GetPeersResult{Values: []netip.AddrPort{peerAddr}}, nil
					},
				}, nil
			}),
			metainfoRequester: stubMetainfoRequester{
				requestFn: func(
					_ context.Context,
					_ protocol.ID,
					_ netip.AddrPort,
				) (metainforequester.Response, error) {
					return metainforequester.Response{
						Info: metainfo.Info{Name: "Bad.Release.exe", Length: 1024},
					}, nil
				},
			},
			banningChecker: stubBanningChecker{err: errors.New("banned")},
			logger:         zap.NewNop().Sugar(),
			persistFn: func(_ context.Context, _ model.Torrent, _ string) error {
				persisted = true
				return nil
			},
		}

		err := fetcher.FetchMetadata(context.Background(), FetchMetadataParams{InfoHash: infoHash}, false)
		require.NoError(t, err)
		assert.False(t, persisted)
	})
}
