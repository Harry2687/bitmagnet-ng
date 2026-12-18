package dhtcrawler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/external"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	tmdb_mocks "github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var errNoopConnPool = errors.New("noop conn pool")

type noopConnPool struct{}

func (noopConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) {
	return nil, errNoopConnPool
}

func (noopConnPool) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errNoopConnPool
}

func (noopConnPool) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	return nil, errNoopConnPool
}

func (noopConnPool) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestCreateTorrentModelSkipsPaddingFiles(t *testing.T) {
	t.Parallel()

	hash := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	info := metainfo.Info{
		Name: "test",
		Files: []metainfo.FileInfo{
			{
				Path:   []string{"foo.txt"},
				Length: 10,
			},
			{
				Path: []string{"attr", "padding.bin"},
				ExtendedFileAttrs: metainfo.ExtendedFileAttrs{
					Attr: "p",
				},
				Length: 20,
			},
			{
				Path:   []string{".pad", "30"},
				Length: 30,
			},
			{
				Path:   []string{"_____padding_file_0_bitcomet____"},
				Length: 15,
			},
			{
				Path:   []string{"bar", "baz.bin"},
				Length: 40,
			},
		},
		PieceLength: 4,
	}

	torrent, err := createTorrentModel(hash, info, false, 10)
	require.NoError(t, err)

	require.Len(t, torrent.Files, 2)
	assert.Equal(t, uint(0), torrent.Files[0].Index)
	assert.Equal(t, uint(4), torrent.Files[1].Index)
	require.True(t, torrent.FilesCount.Valid)
	assert.Equal(t, uint(2), torrent.FilesCount.Uint)
	assert.Equal(t, model.FilesStatusMulti, torrent.FilesStatus)
}

func TestCreateTorrentModelCountsNonPaddingFilesPastThreshold(t *testing.T) {
	t.Parallel()

	hash := protocol.MustParseID("abcdefabcdefabcdefabcdefabcdefabcdefabcd")
	info := metainfo.Info{
		Name: "test",
		Files: []metainfo.FileInfo{
			{
				Path: []string{".pad", "1"},
				ExtendedFileAttrs: metainfo.ExtendedFileAttrs{
					Attr: "p",
				},
				Length: 1,
			},
			{
				Path:   []string{"a.bin"},
				Length: 10,
			},
			{
				Path:   []string{"b.bin"},
				Length: 20,
			},
		},
		PieceLength: 4,
	}

	torrent, err := createTorrentModel(hash, info, false, 1)
	require.NoError(t, err)

	assert.Equal(t, model.FilesStatusOverThreshold, torrent.FilesStatus)
	require.True(t, torrent.FilesCount.Valid)
	assert.Equal(t, uint(2), torrent.FilesCount.Uint)
	require.Len(t, torrent.Files, 1)
	assert.Equal(t, uint(1), torrent.Files[0].Index)
}

func TestCreateTorrentModelSkipsDuplicateFilePaths(t *testing.T) {
	t.Parallel()

	info := metainfo.Info{
		Name: "test",
		Files: []metainfo.FileInfo{
			{Path: []string{"a.txt"}, Length: 1},
			{Path: []string{"a.txt"}, Length: 2},
			{Path: []string{"b.txt"}, Length: 3},
		},
	}

	torrent, err := createTorrentModel(protocol.ID{}, info, false, 100)
	require.NoError(t, err)
	require.Len(t, torrent.Files, 2)

	assert.Equal(t, "a.txt", torrent.Files[0].Path)
	assert.Equal(t, uint(0), torrent.Files[0].Index)
	assert.Equal(t, uint(1), torrent.Files[0].Size)
	assert.Equal(t, "b.txt", torrent.Files[1].Path)
	assert.Equal(t, uint(2), torrent.Files[1].Index)
	assert.Equal(t, uint(3), torrent.Files[1].Size)
	require.True(t, torrent.FilesCount.Valid)
	assert.Equal(t, uint(2), torrent.FilesCount.Uint)
}

func TestExistingTorrentLockQuerySQL(t *testing.T) {
	t.Parallel()

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: noopConnPool{},
	}), &gorm.Config{
		DryRun: true,
	})
	require.NoError(t, err)

	h1 := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	h2 := protocol.MustParseID("fedcba9876543210fedcba9876543210fedcba98")

	sqlStr := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		var rows []model.Torrent

		res := existingTorrentLockQuery(t.Context(), dao.Use(tx), h1, h2).
			UnderlyingDB().
			Find(&rows)
		require.NoError(t, res.Error)

		return res
	})

	assert.Contains(t, sqlStr, `SELECT "torrents"."info_hash" FROM "torrents"`)
	assert.Contains(t, sqlStr, `ORDER BY "torrents"."info_hash"`)
	assert.Contains(t, sqlStr, `FOR SHARE SKIP LOCKED`)
}

func TestFilterExistingTorrentSources(t *testing.T) {
	t.Parallel()

	h1 := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	h2 := protocol.MustParseID("fedcba9876543210fedcba9876543210fedcba98")

	s1 := &model.TorrentsTorrentSource{Source: "dht", InfoHash: h1}
	s2 := &model.TorrentsTorrentSource{Source: "dht", InfoHash: h2}

	assert.Equal(t, []*model.TorrentsTorrentSource{s2}, retainExistingTorrentSources(
		[]*model.Torrent{{InfoHash: h2}},
		[]*model.TorrentsTorrentSource{s1, s2},
	))
	assert.Nil(t, retainExistingTorrentSources(nil, []*model.TorrentsTorrentSource{s1, s2}))
}

func TestCreateTorrentModelPopulatesExtension(t *testing.T) {
	t.Parallel()

	singleHash := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
	single, err := createTorrentModel(singleHash, metainfo.Info{
		Name:   "Sample.Movie.2025.1080p.MKV",
		Length: 2_000_000_000,
	}, false, 100)
	require.NoError(t, err)
	assert.Equal(t, model.FilesStatusSingle, single.FilesStatus)
	assert.Equal(t, model.NewNullString("mkv"), single.Extension)

	multiHash := protocol.MustParseID("fedcba9876543210fedcba9876543210fedcba98")
	multi, err := createTorrentModel(multiHash, metainfo.Info{
		Name: "Sample.Show.S01",
		Files: []metainfo.FileInfo{
			{Path: []string{"Episode.01.MP4"}, Length: 500_000_000},
			{Path: []string{"Subs", "Episode.01.srt"}, Length: 50_000},
		},
	}, false, 100)
	require.NoError(t, err)
	assert.Equal(t, model.FilesStatusMulti, multi.FilesStatus)
	assert.False(t, multi.Extension.Valid)
	require.Len(t, multi.Files, 2)
	assert.Equal(t, model.NewNullString("mp4"), multi.Files[0].Extension)
	assert.Equal(t, model.NewNullString("srt"), multi.Files[1].Extension)
}

type stubClassifierRunner struct {
	fn func(
		ctx context.Context,
		workflow string,
		flags classifier.Flags,
		t model.Torrent,
	) (classification.Result, error)
}

type noopSearch struct {
	search.Search
}

func (s stubClassifierRunner) Run(
	ctx context.Context,
	workflow string,
	flags classifier.Flags,
	t model.Torrent,
) (classification.Result, error) {
	return s.fn(ctx, workflow, flags, t)
}

type stubBlockingManager struct {
	blocked [][]protocol.ID
}

func (*stubBlockingManager) Filter(_ context.Context, hashes []protocol.ID) ([]protocol.ID, error) {
	return hashes, nil
}

func (s *stubBlockingManager) Block(_ context.Context, hashes []protocol.ID, _ bool) error {
	s.blocked = append(s.blocked, hashes)
	return nil
}

func (*stubBlockingManager) Flush(_ context.Context) error {
	return nil
}

func TestShouldBlockPrePersist(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	t.Run("disables external APIs and local search and blocks ErrDeleteTorrent", func(t *testing.T) {
		t.Parallel()

		var (
			gotWorkflow string
			gotFlags    classifier.Flags
		)

		c := &crawler{
			preClassifyEnabled: true,
			classifierWorkflow: "default",
			classifierRunner: stubClassifierRunner{
				fn: func(
					_ context.Context,
					workflow string,
					flags classifier.Flags,
					_ model.Torrent,
				) (classification.Result, error) {
					gotWorkflow = workflow
					gotFlags = flags

					return classification.Result{}, classification.RuntimeError{
						Cause: classification.ErrDeleteTorrent,
					}
				},
			},
		}

		assert.True(t, c.shouldBlockPrePersist(ctx, model.Torrent{Name: "Blocked.Torrent"}))
		assert.Equal(t, "default", gotWorkflow)

		apisEnabled, ok := gotFlags["apis_enabled"].(bool)
		require.True(t, ok)
		assert.False(t, apisEnabled)

		localSearchEnabled, ok := gotFlags["local_search_enabled"].(bool)
		require.True(t, ok)
		assert.False(t, localSearchEnabled)

		prePersist, ok := gotFlags["pre_persist"].(bool)
		require.True(t, ok)
		assert.True(t, prePersist)
	})

	t.Run("fail-open on non-delete error and normal result", func(t *testing.T) {
		t.Parallel()

		cErr := &crawler{
			preClassifyEnabled: true,
			classifierRunner: stubClassifierRunner{
				fn: func(
					_ context.Context,
					_ string,
					_ classifier.Flags,
					_ model.Torrent,
				) (classification.Result, error) {
					return classification.Result{}, errors.New("unexpected classifier error")
				},
			},
		}
		assert.False(t, cErr.shouldBlockPrePersist(ctx, model.Torrent{Name: "Errored.Torrent"}))

		cOK := &crawler{
			preClassifyEnabled: true,
			classifierRunner: stubClassifierRunner{
				fn: func(
					_ context.Context,
					_ string,
					_ classifier.Flags,
					_ model.Torrent,
				) (classification.Result, error) {
					return classification.Result{}, nil
				},
			},
		}
		assert.False(t, cOK.shouldBlockPrePersist(ctx, model.Torrent{Name: "Valid.Torrent"}))
	})

	t.Run("returns false when preClassifyEnabled is false", func(t *testing.T) {
		t.Parallel()

		called := false
		c := &crawler{
			preClassifyEnabled: false,
			classifierRunner: stubClassifierRunner{
				fn: func(
					_ context.Context,
					_ string,
					_ classifier.Flags,
					_ model.Torrent,
				) (classification.Result, error) {
					called = true
					return classification.Result{}, classification.ErrDeleteTorrent
				},
			},
		}

		assert.False(t, c.shouldBlockPrePersist(ctx, model.Torrent{Name: "Anything"}))
		assert.False(t, called)
	})
}

func TestPrePersistBatchWithCoreClassifier(t *testing.T) {
	t.Parallel()

	cfg := classifier.NewDefaultConfig()
	cfg.DeleteXxx = true

	res := classifier.New(classifier.Params{
		Config: cfg,
		TmdbConfig: tmdb.Config{
			Enabled: false,
		},
		Search: lazy.New(func() (search.Search, error) {
			return noopSearch{}, nil
		}),
		TmdbClient: lazy.New(func() (tmdb.Client, error) {
			return tmdb_mocks.NewClient(t), nil
		}),
	})

	runner, err := res.Runner.Get()
	require.NoError(t, err)

	bm := &stubBlockingManager{}
	c := &crawler{
		preClassifyEnabled: true,
		classifierWorkflow: cfg.Workflow,
		classifierRunner:   runner,
		blockingManager:    bm,
		saveFilesThreshold: 100,
	}

	bannedHash := protocol.MustParseID("1111111111111111111111111111111111111111")
	xxxHash := protocol.MustParseID("2222222222222222222222222222222222222222")
	validHash := protocol.MustParseID("3333333333333333333333333333333333333333")

	batch := c.preparePersistBatch(t.Context(), []infoHashWithMetaInfo{
		{
			nodeHasPeersForHash: nodeHasPeersForHash{infoHash: bannedHash},
			metaInfo: metainfo.Info{
				Name:   "Sample.preteen.release.mp4",
				Length: 10_000_000,
			},
		},
		{
			nodeHasPeersForHash: nodeHasPeersForHash{infoHash: xxxHash},
			metaInfo: metainfo.Info{
				Name:   "Adult.Video.XXX.1080p.mp4",
				Length: 500_000_000,
			},
		},
		{
			nodeHasPeersForHash: nodeHasPeersForHash{infoHash: validHash},
			metaInfo: metainfo.Info{
				Name:   "The.Valid.Movie.2024.1080p.mkv",
				Length: 2_000_000_000,
			},
		},
	})

	c.blockPrePersistHashes(t.Context(), batch.hashesToBlock)

	require.Len(t, batch.torrents, 1)
	assert.Equal(t, validHash, batch.torrents[0].InfoHash)
	assert.Contains(t, batch.hashMap, validHash)
	assert.NotContains(t, batch.hashMap, bannedHash)
	assert.NotContains(t, batch.hashMap, xxxHash)
	assert.Len(t, batch.queueJobs, 1)

	require.Len(t, bm.blocked, 1)
	assert.Equal(t, []protocol.ID{bannedHash, xxxHash}, bm.blocked[0])
}

type persistRoundTripFunc func(*http.Request) (*http.Response, error)

func (f persistRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestPrePersistBatchCoalescesExternalClassifier(t *testing.T) {
	t.Parallel()

	var httpCalls atomic.Int32

	httpClient := &http.Client{
		Transport: persistRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			httpCalls.Add(1)

			defer func() {
				_ = r.Body.Close()
			}()

			rec := httptest.NewRecorder()

			type torrentItem struct {
				InfoHash string `json:"infoHash"`
				Name     string `json:"name"`
			}

			var body struct {
				Torrents []torrentItem `json:"torrents"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				rec.WriteHeader(http.StatusBadRequest)
				resp := rec.Result()
				resp.Request = r

				return resp, nil
			}

			type actionItem struct {
				InfoHash    string `json:"infoHash"`
				Action      string `json:"action"`
				ContentType string `json:"contentType,omitempty"`
			}

			actions := make([]actionItem, 0, len(body.Torrents))

			for _, tr := range body.Torrents {
				if tr.Name == "Drop.Malware.Release" {
					actions = append(actions, actionItem{
						InfoHash: tr.InfoHash,
						Action:   "delete",
					})
				} else {
					actions = append(actions, actionItem{
						InfoHash:    tr.InfoHash,
						Action:      "tag",
						ContentType: "movie",
					})
				}
			}

			rec.Header().Set("Content-Type", "application/json")

			if err := json.NewEncoder(rec).Encode(map[string]any{"actions": actions}); err != nil {
				rec.WriteHeader(http.StatusInternalServerError)
			}

			resp := rec.Result()
			resp.Request = r

			return resp, nil
		}),
	}

	runWithPrePersist := func(allowPrePersist bool) (persistBatch, int32) {
		httpCalls.Store(0)

		cfg := classifier.NewDefaultConfig()
		cfg.External.Enabled = true
		cfg.External.Protocol = external.ProtocolArmiger
		cfg.External.URL = "http://armiger-ultra:8096/v1/bitmagnet/classify"
		cfg.External.BatchSize = 2
		cfg.External.MaxBatchWait = 200 * time.Millisecond
		cfg.External.AllowPrePersist = allowPrePersist

		res := classifier.New(classifier.Params{
			Config:             cfg,
			ExternalHTTPClient: httpClient,
			TmdbConfig: tmdb.Config{
				Enabled: false,
			},
			Search: lazy.New(func() (search.Search, error) {
				return noopSearch{}, nil
			}),
			TmdbClient: lazy.New(func() (tmdb.Client, error) {
				return tmdb_mocks.NewClient(t), nil
			}),
		})

		runner, err := res.Runner.Get()
		require.NoError(t, err)

		bm := &stubBlockingManager{}
		c := &crawler{
			preClassifyEnabled: true,
			classifierWorkflow: cfg.Workflow,
			classifierRunner:   runner,
			blockingManager:    bm,
			saveFilesThreshold: 100,
		}

		dropHash := protocol.MustParseID("4444444444444444444444444444444444444444")
		keepHash := protocol.MustParseID("5555555555555555555555555555555555555555")

		batch := c.preparePersistBatch(t.Context(), []infoHashWithMetaInfo{
			{
				nodeHasPeersForHash: nodeHasPeersForHash{infoHash: dropHash},
				metaInfo:            metainfo.Info{Name: "Drop.Malware.Release", Length: 100_000_000},
			},
			{
				nodeHasPeersForHash: nodeHasPeersForHash{infoHash: keepHash},
				metaInfo: metainfo.Info{
					Name:   "Good.Movie.2025.1080p.mkv",
					Length: 2_000_000_000,
				},
			},
		})

		return batch, httpCalls.Load()
	}

	disabledBatch, disabledCalls := runWithPrePersist(false)
	assert.Equal(t, int32(0), disabledCalls)
	assert.Len(t, disabledBatch.torrents, 2)
	assert.Empty(t, disabledBatch.hashesToBlock)

	enabledBatch, enabledCalls := runWithPrePersist(true)
	assert.Equal(t, int32(1), enabledCalls)
	assert.Len(t, enabledBatch.torrents, 1)
	assert.Len(t, enabledBatch.hashesToBlock, 1)
}
