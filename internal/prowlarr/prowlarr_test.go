package prowlarr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/bitmagnet-io/bitmagnet/internal/importer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			assert.Equal(t, "secret-key", r.Header.Get("X-Api-Key"))

			switch r.URL.Path {
			case "/api/v1/indexer":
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
	cfg.URL = "http://prowlarr.local:9696"
	cfg.APIKey = "secret-key"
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
