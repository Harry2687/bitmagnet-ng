package dhtcrawler

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/client"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/ktable"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainforequester"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/handler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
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

func TestMetadataFetcher_CleanupUsesFreshContextWhenExpired(t *testing.T) {
	t.Parallel()

	infoHash := protocol.MustParseID("fedcba9876543210fedcba9876543210fedcba98")
	batchID := "batch-expired-ctx"

	t.Run("enqueueFallbackClassify succeeds with expired parent context", func(t *testing.T) {
		t.Parallel()

		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		t.Cleanup(func() { _ = sqlDB.Close() })

		gormDB, err := gorm.Open(postgres.New(postgres.Config{
			Conn: sqlDB,
		}), &gorm.Config{
			SkipDefaultTransaction: true,
		})
		require.NoError(t, err)

		query := dao.Use(gormDB)
		fetcher := &metadataFetcher{
			dao:    lazy.New(func() (*dao.Query, error) { return query, nil }),
			db:     lazy.New(func() (*gorm.DB, error) { return gormDB, nil }),
			logger: zap.NewNop().Sugar(),
		}

		mock.ExpectQuery(`SELECT \* FROM "torrents"`).
			WithArgs(infoHash, 1).
			WillReturnRows(sqlmock.NewRows([]string{"info_hash", "name"}).AddRow(infoHash, "Fallback.Release.2026"))
		mock.ExpectQuery(`INSERT INTO "queue_jobs"`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("job-1"))
		mock.ExpectExec(`UPDATE import_batches SET metadata_pending = GREATEST\(metadata_pending - 1, 0\)`).
			WithArgs(batchID).
			WillReturnResult(sqlmock.NewResult(0, 1))

		expiredCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()

		require.ErrorIs(t, expiredCtx.Err(), context.DeadlineExceeded)

		err = fetcher.enqueueFallbackClassify(expiredCtx, infoHash, batchID)
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("decrementBatchPending succeeds with expired parent context", func(t *testing.T) {
		t.Parallel()

		sqlDB, mock, err := sqlmock.New()
		require.NoError(t, err)
		t.Cleanup(func() { _ = sqlDB.Close() })

		gormDB, err := gorm.Open(postgres.New(postgres.Config{
			Conn: sqlDB,
		}), &gorm.Config{
			SkipDefaultTransaction: true,
		})
		require.NoError(t, err)

		fetcher := &metadataFetcher{
			db:     lazy.New(func() (*gorm.DB, error) { return gormDB, nil }),
			logger: zap.NewNop().Sugar(),
		}

		mock.ExpectExec(`UPDATE import_batches SET metadata_pending = GREATEST\(metadata_pending - 1, 0\)`).
			WithArgs(batchID).
			WillReturnResult(sqlmock.NewResult(0, 1))

		expiredCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()

		require.ErrorIs(t, expiredCtx.Err(), context.DeadlineExceeded)

		fetcher.decrementBatchPending(expiredCtx, batchID)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}
