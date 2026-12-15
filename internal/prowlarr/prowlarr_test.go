package prowlarr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const (
	testProwlarrURL    = "http://prowlarr.local:9696"
	testProwlarrAPIKey = "secret-key"
	testIndexersPath   = "/api/v1/indexer"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type fakeImporter struct {
	mu    sync.Mutex
	items []importer.Item
}

func (f *fakeImporter) New(_ context.Context, _ importer.Info) importer.ActiveImport {
	return &fakeActiveImport{parent: f}
}

type fakeActiveImport struct {
	parent *fakeImporter
	closed bool
	stats  importer.ImportStats
}

func (a *fakeActiveImport) Import(items ...importer.Item) error {
	a.parent.mu.Lock()
	defer a.parent.mu.Unlock()

	for _, it := range items {
		a.parent.items = append(a.parent.items, it)
		a.stats.ImportedItems++
	}

	return nil
}

func (*fakeActiveImport) Drain() {}

func (a *fakeActiveImport) Closed() bool {
	return a.closed
}

func (a *fakeActiveImport) Close() error {
	a.closed = true
	return nil
}

func (*fakeActiveImport) Err() error {
	return nil
}

func (a *fakeActiveImport) Stats() importer.ImportStats {
	return a.stats
}

func TestIsBitmagnetSelf(t *testing.T) {
	t.Parallel()

	assert.True(t, IsBitmagnetSelf(Indexer{Name: "My Bitmagnet"}))
	assert.True(t, IsBitmagnetSelf(Indexer{DefinitionName: "bitmagnet"}))
	assert.True(t, IsBitmagnetSelf(Indexer{
		Name: "Custom Torznab",
		Fields: []IndexerField{
			{Name: "baseUrl", Value: "http://bitmagnet:3333/torznab"},
		},
	}))
	assert.False(t, IsBitmagnetSelf(Indexer{
		Name:           "1337x",
		DefinitionName: "1337x",
		Protocol:       protocolTorrent,
		Fields: []IndexerField{
			{Name: "baseUrl", Value: "https://1337x.to"},
		},
	}))
}

func TestServiceSyncIncrementalAndSelfLoopGuard(t *testing.T) {
	t.Parallel()

	indexers := []Indexer{
		{ID: 1, Name: "Bitmagnet", DefinitionName: "bitmagnet", Protocol: protocolTorrent, Enable: true},
		{ID: 2, Name: "NZBGeek", DefinitionName: "nzbgeek", Protocol: "usenet", Enable: true},
		{ID: 3, Name: "Disabled Tracker", DefinitionName: "disabled", Protocol: protocolTorrent, Enable: false},
		{ID: 4, Name: "Linux Tracker", DefinitionName: "linuxtracker", Protocol: protocolTorrent, Enable: true},
	}

	indexersJSON, err := json.Marshal(indexers)
	require.NoError(t, err)

	firstRSS := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed">
  <channel>
    <item>
      <title>Debian.12.9.ISO</title>
      <guid>guid-2</guid>
      <pubDate>Tue, 02 Apr 2024 12:00:00 +0000</pubDate>
      <torznab:attr name="infohash" value="2222222222222222222222222222222222222222"/>
      <torznab:attr name="size" value="1000000"/>
    </item>
    <item>
      <title>Debian.12.8.ISO</title>
      <guid>guid-1</guid>
      <pubDate>Mon, 01 Apr 2024 12:00:00 +0000</pubDate>
      <torznab:attr name="infohash" value="1111111111111111111111111111111111111111"/>
      <torznab:attr name="size" value="900000"/>
    </item>
  </channel>
</rss>`

	secondRSS := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed">
  <channel>
    <item>
      <title>Debian.12.10.ISO</title>
      <guid>guid-3</guid>
      <pubDate>Wed, 03 Apr 2024 12:00:00 +0000</pubDate>
      <torznab:attr name="infohash" value="3333333333333333333333333333333333333333"/>
      <torznab:attr name="size" value="1100000"/>
    </item>
    <item>
      <title>Debian.12.9.ISO</title>
      <guid>guid-2</guid>
      <pubDate>Tue, 02 Apr 2024 12:00:00 +0000</pubDate>
      <torznab:attr name="infohash" value="2222222222222222222222222222222222222222"/>
      <torznab:attr name="size" value="1000000"/>
    </item>
  </channel>
</rss>`

	rssCalls := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			assert.Equal(t, testProwlarrAPIKey, r.Header.Get("X-Api-Key"))

			switch r.URL.Path {
			case testIndexersPath:
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(indexersJSON)),
					Header:     make(http.Header),
				}, nil
			case "/4/api":
				rssCalls++
				body := firstRSS
				if rssCalls > 1 {
					body = secondRSS
				}

				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(body)),
					Header:     make(http.Header),
				}, nil
			default:
				return nil, errors.New("unexpected path: " + r.URL.Path)
			}
		}),
	}

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.URL = testProwlarrURL
	cfg.APIKey = testProwlarrAPIKey
	cfg.RateLimit = 0

	store := NewMemoryStore()
	imp := &fakeImporter{}
	svc := NewService(cfg, store, imp, client, nil)
	ctx := context.Background()

	res1, err := svc.SyncAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, res1.IndexersSynced)
	assert.Equal(t, 0, res1.IndexersFailed)
	assert.Equal(t, 2, res1.ItemsFound)
	assert.Equal(t, 2, res1.Imported)
	require.Len(t, imp.items, 2)
	assert.Equal(t, "prowlarr:linux-tracker", imp.items[0].Source)
	assert.Contains(t, imp.items[0].Tags, "prowlarr")

	// Second sync should only import guid-3 and stop at guid-2.
	res2, err := svc.SyncAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, res2.IndexersSynced)
	assert.Equal(t, 1, res2.ItemsFound)
	assert.Equal(t, 1, res2.Imported)
	require.Len(t, imp.items, 3)
	assert.Equal(t, "3333333333333333333333333333333333333333", imp.items[2].InfoHash.String())

	st, err := svc.Status(ctx)
	require.NoError(t, err)
	assert.True(t, st.Enabled)
	assert.True(t, st.Configured)
	require.Len(t, st.Indexers, 1)
	assert.Equal(t, 3, st.Indexers[0].TotalImported)
	require.NotNil(t, st.Indexers[0].LastGUID)
	assert.Equal(t, "guid-3", *st.Indexers[0].LastGUID)
}

func TestDownloadTorrentMagnetRedirect(t *testing.T) {
	t.Parallel()

	magnet := "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&dn=Linux.ISO"

	cfg := NewDefaultConfig()
	cfg.URL = testProwlarrURL
	cfg.APIKey = testProwlarrAPIKey

	httpClient := &http.Client{
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Scheme == "magnet" {
				return http.ErrUseLastResponse
			}

			return nil
		},
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			assert.Equal(t, testProwlarrAPIKey, r.Header.Get("X-Api-Key"))

			h := make(http.Header)
			h.Set("Location", magnet)

			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     h,
				Body:       io.NopCloser(bytes.NewBuffer(nil)),
			}, nil
		}),
	}

	cl, err := NewClient(cfg, httpClient)
	require.NoError(t, err)

	res, err := cl.DownloadTorrent(context.Background(), "http://prowlarr.local:9696/4/download?id=1")
	require.NoError(t, err)
	assert.Equal(t, magnet, res.MagnetURI)
	assert.Empty(t, res.TorrentBytes)

	// Also verify 301 magnet redirect with an unescaped '%' in dn that causes net/http's url.Parse to fail.
	magnetMalformedDN := "magnet:?xt=urn:btih:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb&dn=100%_Complete"
	malformedClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			h := make(http.Header)
			h.Set("Location", magnetMalformedDN)

			return &http.Response{
				StatusCode: http.StatusMovedPermanently,
				Header:     h,
				Body:       io.NopCloser(bytes.NewBuffer(nil)),
			}, nil
		}),
	}

	clMalformed, err := NewClient(cfg, malformedClient)
	require.NoError(t, err)

	resMalformed, err := clMalformed.DownloadTorrent(
		context.Background(),
		"http://prowlarr.local:9696/4/download?id=2",
	)
	require.NoError(t, err)
	assert.Equal(t, magnetMalformedDN, resMalformed.MagnetURI)
}

func TestServiceLogsFirstFailureAndIncludesReason(t *testing.T) {
	t.Parallel()

	indexers := []Indexer{
		{ID: 8, Name: "LimeTorrents", DefinitionName: "limetorrents", Protocol: protocolTorrent, Enable: true},
	}

	indexersJSON, err := json.Marshal(indexers)
	require.NoError(t, err)

	rssBody := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <item>
    <title>Item.One</title>
    <guid>g-1</guid>
    <enclosure url="http://prowlarr.local:9696/8/download?id=1" type="application/x-bittorrent"/>
  </item>
  <item>
    <title>Item.Two</title>
    <guid>g-2</guid>
    <enclosure url="http://prowlarr.local:9696/8/download?id=2" type="application/x-bittorrent"/>
  </item>
</channel></rss>`

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case testIndexersPath:
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(indexersJSON)),
					Header:     make(http.Header),
				}, nil
			case "/8/api":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(rssBody)),
					Header:     make(http.Header),
				}, nil
			case "/8/download":
				return &http.Response{
					StatusCode: http.StatusBadGateway,
					Body:       io.NopCloser(bytes.NewBufferString("bad gateway")),
					Header:     make(http.Header),
				}, nil
			default:
				return nil, errors.New("unexpected path: " + r.URL.Path)
			}
		}),
	}

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.URL = testProwlarrURL
	cfg.APIKey = testProwlarrAPIKey
	cfg.RateLimit = 0

	core, logs := observer.New(zapcore.DebugLevel)
	store := NewMemoryStore()
	imp := &fakeImporter{}

	svc := NewService(cfg, store, imp, httpClient, zap.New(core).Sugar())
	defer svc.Close()

	res, err := svc.SyncAll(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, res.IndexersFailed)
	require.Len(t, res.Errors, 1)
	assert.Contains(t, res.Errors[0], "HTTP 502")

	warnEntries := logs.FilterLevelExact(zapcore.WarnLevel).All()
	require.Len(t, warnEntries, 1)
	assert.Equal(t, "failed to resolve Prowlarr item", warnEntries[0].Message)

	debugEntries := logs.FilterLevelExact(zapcore.DebugLevel).All()
	require.Len(t, debugEntries, 1)
}

func TestServiceCircuitBreakerOnConsecutiveDownloadFailures(t *testing.T) {
	t.Parallel()

	indexers := []Indexer{
		{ID: 7, Name: "Broken Tracker", DefinitionName: "broken", Protocol: protocolTorrent, Enable: true},
	}

	indexersJSON, err := json.Marshal(indexers)
	require.NoError(t, err)

	var itemsBuf bytes.Buffer
	_, _ = itemsBuf.WriteString(`<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel>`)

	for i := range 20 {
		fmt.Fprintf(
			&itemsBuf,
			`<item><title>Item %d</title><guid>g-%d</guid>`+
				`<enclosure url="http://prowlarr.local:9696/7/download?id=%d" `+
				`type="application/x-bittorrent"/></item>`,
			i,
			i,
			i,
		)
	}

	_, _ = itemsBuf.WriteString(`</channel></rss>`)
	rssBody := itemsBuf.String()

	var downloadCalls atomic.Int32

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case testIndexersPath:
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(indexersJSON)),
					Header:     make(http.Header),
				}, nil
			case "/7/api":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(rssBody)),
					Header:     make(http.Header),
				}, nil
			case "/7/download":
				downloadCalls.Add(1)

				return &http.Response{
					StatusCode: http.StatusServiceUnavailable,
					Body:       io.NopCloser(bytes.NewBufferString("blocked")),
					Header:     make(http.Header),
				}, nil
			default:
				return nil, errors.New("unexpected path: " + r.URL.Path)
			}
		}),
	}

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.URL = testProwlarrURL
	cfg.APIKey = testProwlarrAPIKey
	cfg.RateLimit = 0

	store := NewMemoryStore()
	imp := &fakeImporter{}

	svc := NewService(cfg, store, imp, httpClient, nil)
	defer svc.Close()

	res, err := svc.SyncAll(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, res.IndexersSynced)
	assert.Equal(t, 1, res.IndexersFailed)
	assert.Equal(t, int32(maxConsecutiveDownloadFailures), downloadCalls.Load())
	assert.Equal(t, 20, res.Failed)
	require.Len(t, res.Errors, 1)
	assert.Contains(t, res.Errors[0], "consecutive torrent download failures")
}

func TestServiceTriggerSyncAsyncAndConcurrencyGuard(t *testing.T) {
	t.Parallel()

	indexers := []Indexer{
		{ID: 4, Name: "Slow Tracker", DefinitionName: "slow", Protocol: protocolTorrent, Enable: true},
	}

	indexersJSON, err := json.Marshal(indexers)
	require.NoError(t, err)

	rssBody := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed">
  <channel>
    <item>
      <title>Ubuntu.24.04.ISO</title>
      <guid>guid-1</guid>
      <torznab:attr name="infohash" value="4444444444444444444444444444444444444444"/>
    </item>
  </channel>
</rss>`

	startedCh := make(chan struct{})
	releaseCh := make(chan struct{})

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case testIndexersPath:
				close(startedCh)
				<-releaseCh

				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(indexersJSON)),
					Header:     make(http.Header),
				}, nil
			case "/4/api":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(rssBody)),
					Header:     make(http.Header),
				}, nil
			default:
				return nil, errors.New("unexpected path: " + r.URL.Path)
			}
		}),
	}

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.URL = testProwlarrURL
	cfg.APIKey = testProwlarrAPIKey
	cfg.RateLimit = 0

	store := NewMemoryStore()
	imp := &fakeImporter{}

	svc := NewService(cfg, store, imp, httpClient, nil)
	defer svc.Close()

	first, err := svc.TriggerSync(nil)
	require.NoError(t, err)
	assert.True(t, first.Started)
	assert.False(t, first.AlreadyRunning)

	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async sync to start")
	}

	stRunning, err := svc.Status(context.Background())
	require.NoError(t, err)
	assert.True(t, stRunning.Syncing)

	second, err := svc.TriggerSync(nil)
	require.NoError(t, err)
	assert.False(t, second.Started)
	assert.True(t, second.AlreadyRunning)

	close(releaseCh)

	require.Eventually(t, func() bool {
		st, stErr := svc.Status(context.Background())
		return stErr == nil && !st.Syncing && len(st.Indexers) == 1 && st.Indexers[0].TotalImported == 1
	}, 2*time.Second, 10*time.Millisecond)
}
