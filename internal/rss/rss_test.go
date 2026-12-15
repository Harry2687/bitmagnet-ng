package rss

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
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

		if it.FetchMetadata && len(it.Files) == 0 {
			a.stats.MetadataPending++
		}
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

func buildTestTorrentBytes(t *testing.T, name string, files []metainfo.FileInfo) ([]byte, protocol.ID) {
	t.Helper()

	info := metainfo.Info{
		Name:        name,
		PieceLength: 16384,
		Pieces:      make([]byte, 20),
	}

	if len(files) > 0 {
		info.Files = files
	} else {
		info.Length = 4096
	}

	infoBytes, err := bencode.Marshal(info)
	require.NoError(t, err)

	mi := metainfo.MetaInfo{
		InfoBytes: infoBytes,
	}

	var buf bytes.Buffer

	require.NoError(t, mi.Write(&buf))

	rawHash := mi.HashInfoBytes()

	var hash protocol.ID

	copy(hash[:], rawHash[:])

	return buf.Bytes(), hash
}

func TestParseFeedRSSAndTorznab(t *testing.T) {
	t.Parallel()

	rawXML := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed">
  <channel>
    <title>Test Tracker</title>
    <item>
      <title>Ubuntu.24.04.LTS.ISO</title>
      <guid>ubuntu-2404</guid>
      <pubDate>Mon, 01 Apr 2024 12:00:00 +0000</pubDate>
      <link>magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&amp;dn=Ubuntu.24.04</link>
      <torznab:attr name="size" value="2147483648"/>
      <torznab:attr name="seeders" value="42"/>
      <torznab:attr name="peers" value="50"/>
      <torznab:attr name="category" value="4000"/>
    </item>
    <item>
      <title>Example.Movie.2024.1080p.BluRay</title>
      <guid>movie-1</guid>
      <pubDate>Tue, 02 Apr 2024 15:30:00 +0000</pubDate>
      <torznab:attr name="infohash" value="fedcba9876543210fedcba9876543210fedcba98"/>
      <torznab:attr name="size" value="5000000000"/>
      <torznab:attr name="seeders" value="15"/>
      <torznab:attr name="leechers" value="3"/>
      <torznab:attr name="category" value="2000"/>
      <torznab:attr name="imdb" value="0133093"/>
    </item>
  </channel>
</rss>`

	entries, err := ParseFeed([]byte(rawXML))
	require.NoError(t, err)
	require.Len(t, entries, 2)

	assert.Equal(t, "Ubuntu.24.04.LTS.ISO", entries[0].Title)
	assert.Equal(t, "0123456789abcdef0123456789abcdef01234567", entries[0].InfoHash.String())
	assert.Equal(t, uint(2147483648), entries[0].Size)
	assert.Equal(t, model.NewNullUint(42), entries[0].Seeders)
	assert.Equal(t, model.NewNullUint(8), entries[0].Leechers)
	assert.Equal(t, model.NewNullContentType(model.ContentTypeSoftware), entries[0].ContentType)

	assert.Equal(t, "fedcba9876543210fedcba9876543210fedcba98", entries[1].InfoHash.String())
	assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), entries[1].ContentType)
	assert.Equal(t, model.NewNullString("imdb"), entries[1].ContentSource)
	assert.Equal(t, model.NewNullString("tt0133093"), entries[1].ContentID)
	assert.Equal(t, model.NewNullUint(3), entries[1].Leechers)
}

func TestParseFeedAtom(t *testing.T) {
	t.Parallel()

	rawAtom := `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>Atom Releases</title>
  <entry>
    <id>urn:uuid:1234</id>
    <title>Show.S01E01.1080p.WEB-DL</title>
    <updated>2024-05-01T10:00:00Z</updated>
    <link rel="enclosure" type="application/x-bittorrent" href="https://example.org/show.torrent" length="1048576"/>
    <category term="5000"/>
  </entry>
</feed>`

	entries, err := ParseFeed([]byte(rawAtom))
	require.NoError(t, err)
	require.Len(t, entries, 1)

	assert.Equal(t, "Show.S01E01.1080p.WEB-DL", entries[0].Title)
	assert.Equal(t, "https://example.org/show.torrent", entries[0].TorrentURL)
	assert.Equal(t, uint(1048576), entries[0].Size)
	assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), entries[0].ContentType)
}

func TestParseTorrentBytesFiltersPadding(t *testing.T) {
	t.Parallel()

	torrentBytes, expectedHash := buildTestTorrentBytes(t, "AlbumPack", []metainfo.FileInfo{
		{Length: 12345, Path: []string{"01-track.flac"}},
		{Length: 512, Path: []string{".pad", "512"}},
		{Length: 67890, Path: []string{"02-track.flac"}},
	})

	meta, err := ParseTorrentBytes(torrentBytes)
	require.NoError(t, err)
	assert.Equal(t, expectedHash, meta.InfoHash)
	assert.Equal(t, "AlbumPack", meta.Name)
	require.Len(t, meta.Files, 2)
	assert.Equal(t, "01-track.flac", meta.Files[0].Path)
	assert.Equal(t, "02-track.flac", meta.Files[1].Path)
}

func TestServiceCRUDAndSSRFGuard(t *testing.T) {
	t.Parallel()

	store := NewMemoryStore()
	imp := &fakeImporter{}
	svc := NewService(NewDefaultConfig(), store, imp, &http.Client{}, nil)
	ctx := context.Background()

	_, err := svc.Create(ctx, CreateInput{
		Name: "Local Feed",
		URL:  "http://127.0.0.1:8080/feed.xml",
	})
	require.Error(t, err)

	created, err := svc.Create(ctx, CreateInput{
		Name:        "Linux ISOs",
		URL:         "https://releases.example.com/rss.xml",
		DefaultTags: []string{"linux", "verified"},
		Headers:     map[string]string{"Authorization": "Bearer secret", "X-Custom": "1"},
	})
	require.NoError(t, err)
	assert.Equal(t, "rss:linux-isos", created.SourceKey)
	assert.True(t, created.Enabled)
	assert.Equal(t, defaultPollIntervalSecs, created.PollIntervalSeconds)
	assert.Equal(t, []string{"Authorization", "X-Custom"}, created.HeaderKeys())

	newName := "Linux ISO Releases"
	updated, err := svc.Update(ctx, UpdateInput{
		ID:   created.ID,
		Name: &newName,
	})
	require.NoError(t, err)
	assert.Equal(t, "Linux ISO Releases", updated.Name)
	assert.Equal(t, "Bearer secret", updated.Headers["Authorization"])

	cleared, err := svc.Update(ctx, UpdateInput{
		ID:           created.ID,
		ClearHeaders: true,
	})
	require.NoError(t, err)
	assert.Empty(t, cleared.Headers)

	require.NoError(t, svc.Delete(ctx, created.ID))

	_, err = svc.Get(ctx, created.ID)
	require.ErrorIs(t, err, ErrFeedNotFound)
}

func TestServicePollNowAndTestURL(t *testing.T) {
	t.Parallel()

	torrentBytes, torrentHash := buildTestTorrentBytes(t, "SingleRelease.mkv", nil)

	feedXML := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Mock Feed</title>
    <item>
      <title>Magnet.Release.2025</title>
      <link>magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&amp;dn=Magnet.Release.2025</link>
    </item>
    <item>
      <title>TorrentFile.Release.2025</title>
      <enclosure url="https://feeds.example.com/file.torrent" type="application/x-bittorrent" length="4096"/>
    </item>
  </channel>
</rss>`

	var gotAuthHeader string

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotAuthHeader = r.Header.Get("X-Api-Key")

			switch r.URL.String() {
			case "https://feeds.example.com/rss.xml":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(feedXML)),
					Header:     make(http.Header),
				}, nil
			case "https://feeds.example.com/file.torrent":
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewReader(torrentBytes)),
					Header:     make(http.Header),
				}, nil
			default:
				return nil, errors.New("unexpected URL: " + r.URL.String())
			}
		}),
	}

	store := NewMemoryStore()
	imp := &fakeImporter{}
	svc := NewService(NewDefaultConfig(), store, imp, client, nil)
	ctx := context.Background()

	testRes := svc.TestURL(ctx, "https://feeds.example.com/rss.xml", map[string]string{"X-API-Key": "tok123"})
	assert.True(t, testRes.OK)
	assert.Equal(t, 2, testRes.ItemsFound)
	assert.Equal(t, []string{"Magnet.Release.2025", "TorrentFile.Release.2025"}, testRes.SampleTitles)
	assert.Equal(t, "tok123", gotAuthHeader)

	ct := "movie"
	feed, err := svc.Create(ctx, CreateInput{
		Name:               "Mock Tracker",
		URL:                "https://feeds.example.com/rss.xml",
		DefaultContentType: &ct,
		DefaultTags:        []string{"curated"},
		Headers:            map[string]string{"X-API-Key": "tok123"},
	})
	require.NoError(t, err)

	res, err := svc.PollNow(ctx, feed.ID)
	require.NoError(t, err)
	require.NoError(t, res.Err)
	assert.Equal(t, 2, res.ItemsFound)
	assert.Equal(t, 2, res.Imported)
	assert.Equal(t, 0, res.Failed)
	assert.Equal(t, 1, res.MetadataPending)
	assert.NotNil(t, res.Feed.LastPolledAt)
	assert.Nil(t, res.Feed.LastError)
	assert.Equal(t, 2, res.Feed.TotalImported)

	require.Len(t, imp.items, 2)
	assert.Equal(t, "rss:mock-tracker", imp.items[0].Source)
	assert.Equal(t, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", imp.items[0].InfoHash.String())
	assert.Equal(t, []string{"rss", "curated"}, imp.items[0].Tags)
	assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), imp.items[0].ContentType)

	assert.Equal(t, torrentHash, imp.items[1].InfoHash)
	require.Len(t, imp.items[1].Files, 1)
	assert.Equal(t, "SingleRelease.mkv", imp.items[1].Files[0].Path)

	// Immediately calling PollDue should skip the freshly polled feed.
	require.NoError(t, svc.PollDue(ctx))
	assert.Len(t, imp.items, 2)
}

func TestFeedIsDue(t *testing.T) {
	t.Parallel()

	now := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-16 * time.Minute)
	recent := now.Add(-5 * time.Minute)

	assert.True(t, Feed{Enabled: true, PollIntervalSeconds: 900}.IsDue(now))
	assert.False(t, Feed{Enabled: false, PollIntervalSeconds: 900}.IsDue(now))
	assert.True(t, Feed{Enabled: true, PollIntervalSeconds: 900, LastPolledAt: &past}.IsDue(now))
	assert.False(t, Feed{Enabled: true, PollIntervalSeconds: 900, LastPolledAt: &recent}.IsDue(now))
}

func TestServicePollNowHandlesMagnetRedirectAndLogsFirstFailure(t *testing.T) {
	t.Parallel()

	magnet := "magnet:?xt=urn:btih:cccccccccccccccccccccccccccccccccccccccc&dn=100%_Linux_ISO"
	feedXML := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Redirect Feed</title>
    <item>
      <title>Redirected.Magnet.Release</title>
      <enclosure url="https://feeds.example.com/dl/1" type="application/x-bittorrent"/>
    </item>
    <item>
      <title>Broken.Release</title>
      <enclosure url="https://feeds.example.com/dl/broken" type="application/x-bittorrent"/>
    </item>
  </channel>
</rss>`

	client := NewHTTPClient(NewDefaultConfig())
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case "https://feeds.example.com/redirect-rss.xml":
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(feedXML)),
				Header:     make(http.Header),
			}, nil
		case "https://feeds.example.com/dl/1":
			h := make(http.Header)
			h.Set("Location", magnet)

			return &http.Response{
				StatusCode: http.StatusMovedPermanently,
				Body:       io.NopCloser(bytes.NewBuffer(nil)),
				Header:     h,
			}, nil
		case "https://feeds.example.com/dl/broken":
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewBufferString("not found")),
				Header:     make(http.Header),
			}, nil
		default:
			return nil, errors.New("unexpected URL: " + r.URL.String())
		}
	})

	core, logs := observer.New(zapcore.DebugLevel)
	store := NewMemoryStore()
	imp := &fakeImporter{}
	svc := NewService(NewDefaultConfig(), store, imp, client, zap.New(core).Sugar())
	ctx := context.Background()

	feed, err := svc.Create(ctx, CreateInput{
		Name: "Redirect Tracker",
		URL:  "https://feeds.example.com/redirect-rss.xml",
	})
	require.NoError(t, err)

	res, err := svc.PollNow(ctx, feed.ID)
	require.NoError(t, err)
	require.NoError(t, res.Err)
	assert.Equal(t, 2, res.ItemsFound)
	assert.Equal(t, 1, res.Imported)
	assert.Equal(t, 1, res.Failed)
	require.Len(t, imp.items, 1)
	assert.Equal(t, "cccccccccccccccccccccccccccccccccccccccc", imp.items[0].InfoHash.String())

	warnEntries := logs.FilterLevelExact(zapcore.WarnLevel).All()
	require.Len(t, warnEntries, 1)
	assert.Equal(t, "failed to resolve RSS feed item", warnEntries[0].Message)
}
