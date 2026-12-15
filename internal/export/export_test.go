package export

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memoryBackend struct {
	metadataSources    []model.MetadataSource
	contentCollections []model.ContentCollection
	contents           []ContentRecord
	torrentSources     []model.TorrentSource
	torrents           []TorrentRecord
	torrentContents    []TorrentContentRecord
	reclassifyHashes   []protocol.ID
}

func (m *memoryBackend) ListMetadataSources(_ context.Context) ([]model.MetadataSource, error) {
	return m.metadataSources, nil
}

func (m *memoryBackend) ListContentCollections(
	_ context.Context,
	since *time.Time,
) ([]model.ContentCollection, error) {
	out := make([]model.ContentCollection, 0, len(m.contentCollections))

	for _, c := range m.contentCollections {
		if since != nil && c.UpdatedAt.Before(*since) {
			continue
		}

		out = append(out, c)
	}

	return out, nil
}

func (m *memoryBackend) ListContentBatch(
	_ context.Context,
	since *time.Time,
	cursor ContentCursor,
	limit int,
) ([]ContentRecord, ContentCursor, error) {
	out := make([]ContentRecord, 0, limit)

	for _, c := range m.contents {
		if since != nil && c.UpdatedAt.Before(*since) {
			continue
		}

		if cursor.HasCursor && !c.UpdatedAt.After(cursor.UpdatedAt) && c.ID <= cursor.ID {
			continue
		}

		out = append(out, c)
		if len(out) == limit {
			break
		}
	}

	if len(out) == 0 {
		return nil, ContentCursor{}, nil
	}

	last := out[len(out)-1]

	return out, ContentCursor{
		UpdatedAt: last.UpdatedAt,
		Type:      last.Type,
		Source:    last.Source,
		ID:        last.ID,
		HasCursor: true,
	}, nil
}

func (m *memoryBackend) ListTorrentSources(_ context.Context) ([]model.TorrentSource, error) {
	return m.torrentSources, nil
}

func (m *memoryBackend) ListTorrentBatch(
	_ context.Context,
	since *time.Time,
	includePieces bool,
	cursor TorrentCursor,
	limit int,
) ([]TorrentRecord, TorrentCursor, error) {
	out := make([]TorrentRecord, 0, limit)

	for _, t := range m.torrents {
		if since != nil && t.UpdatedAt.Before(*since) {
			continue
		}

		if cursor.HasCursor &&
			!t.UpdatedAt.After(cursor.UpdatedAt) &&
			bytes.Compare(t.InfoHash[:], cursor.InfoHash[:]) <= 0 {
			continue
		}

		rec := t
		if !includePieces {
			rec.Pieces = nil
		}

		out = append(out, rec)
		if len(out) == limit {
			break
		}
	}

	if len(out) == 0 {
		return nil, TorrentCursor{}, nil
	}

	last := out[len(out)-1]

	return out, TorrentCursor{
		UpdatedAt: last.UpdatedAt,
		InfoHash:  last.InfoHash,
		HasCursor: true,
	}, nil
}

func (m *memoryBackend) ListTorrentContentBatch(
	_ context.Context,
	since *time.Time,
	cursor TorrentContentCursor,
	limit int,
) ([]TorrentContentRecord, TorrentContentCursor, error) {
	out := make([]TorrentContentRecord, 0, limit)

	for _, tc := range m.torrentContents {
		if since != nil && tc.UpdatedAt.Before(*since) {
			continue
		}

		id := tc.InfoHash.String()
		if cursor.HasCursor && !tc.UpdatedAt.After(cursor.UpdatedAt) && id <= cursor.ID {
			continue
		}

		out = append(out, tc)
		if len(out) == limit {
			break
		}
	}

	if len(out) == 0 {
		return nil, TorrentContentCursor{}, nil
	}

	last := out[len(out)-1]

	return out, TorrentContentCursor{
		UpdatedAt: last.UpdatedAt,
		ID:        last.InfoHash.String(),
		HasCursor: true,
	}, nil
}

func (m *memoryBackend) UpsertMetadataSources(_ context.Context, items []model.MetadataSource) error {
	m.metadataSources = append(m.metadataSources, items...)
	return nil
}

func (m *memoryBackend) UpsertContentCollections(_ context.Context, items []model.ContentCollection) error {
	m.contentCollections = append(m.contentCollections, items...)
	return nil
}

func (m *memoryBackend) UpsertContents(_ context.Context, items []ContentRecord) error {
	m.contents = append(m.contents, items...)
	return nil
}

func (m *memoryBackend) UpsertTorrentSources(_ context.Context, items []model.TorrentSource) error {
	m.torrentSources = append(m.torrentSources, items...)
	return nil
}

func (m *memoryBackend) UpsertTorrents(_ context.Context, items []TorrentRecord) error {
	m.torrents = append(m.torrents, items...)
	return nil
}

func (m *memoryBackend) UpsertTorrentContents(_ context.Context, items []TorrentContentRecord) error {
	m.torrentContents = append(m.torrentContents, items...)
	return nil
}

func (m *memoryBackend) EnqueueReclassify(_ context.Context, hashes []protocol.ID) error {
	m.reclassifyHashes = append(m.reclassifyHashes, hashes...)
	return nil
}

const testSourceTMDB = "tmdb"

func sampleSource(t *testing.T) (backend *memoryBackend, firstAt time.Time, secondAt time.Time) {
	t.Helper()

	t1 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2025, 1, 2, 10, 0, 0, 0, time.UTC)

	hash1, err := protocol.ParseID("0123456789abcdef0123456789abcdef01234567")
	require.NoError(t, err)

	hash2, err := protocol.ParseID("fedcba9876543210fedcba9876543210fedcba98")
	require.NoError(t, err)

	return &memoryBackend{
		metadataSources: []model.MetadataSource{
			{Key: testSourceTMDB, Name: "TMDB", CreatedAt: t1, UpdatedAt: t1},
		},
		contentCollections: []model.ContentCollection{
			{Type: "genre", Source: testSourceTMDB, ID: "28", Name: "Action", CreatedAt: t1, UpdatedAt: t1},
		},
		contents: []ContentRecord{
			{
				Type:        model.ContentTypeMovie,
				Source:      testSourceTMDB,
				ID:          "603",
				Title:       "The Matrix",
				ReleaseYear: 1999,
				CreatedAt:   t1,
				UpdatedAt:   t1,
				Attributes: []ContentAttributeItem{
					{Source: "imdb", Key: "id", Value: "tt0133093", CreatedAt: t1, UpdatedAt: t1},
				},
				CollectionRefs: []ContentCollectionRef{
					{Type: "genre", Source: testSourceTMDB, ID: "28"},
				},
			},
		},
		torrentSources: []model.TorrentSource{
			{Key: "dht", Name: "DHT", CreatedAt: t1, UpdatedAt: t1},
		},
		torrents: []TorrentRecord{
			{
				InfoHash:    hash1,
				Name:        "The.Matrix.1999.1080p.BluRay.mkv",
				Size:        1000000,
				FilesStatus: model.FilesStatusSingle,
				FilesCount:  model.NewNullUint(1),
				CreatedAt:   t1,
				UpdatedAt:   t1,
				Files: []TorrentFileRecord{
					{
						Index:     0,
						Path:      "The.Matrix.1999.1080p.BluRay.mkv",
						Size:      1000000,
						CreatedAt: t1,
						UpdatedAt: t1,
					},
				},
				Sources: []TorrentSourceLink{
					{Source: "dht", Seeders: model.NewNullUint(10), CreatedAt: t1, UpdatedAt: t1},
				},
				Tags: []string{"hd"},
			},
			{
				InfoHash:    hash2,
				Name:        "Ubuntu.24.04.LTS.ISO",
				Size:        2000000,
				FilesStatus: model.FilesStatusSingle,
				FilesCount:  model.NewNullUint(1),
				CreatedAt:   t2,
				UpdatedAt:   t2,
			},
		},
		torrentContents: []TorrentContentRecord{
			{
				InfoHash:      hash1,
				ContentType:   model.NewNullContentType(model.ContentTypeMovie),
				ContentSource: model.NewNullString(testSourceTMDB),
				ContentID:     model.NewNullString("603"),
				PublishedAt:   t1,
				Size:          1000000,
				CreatedAt:     t1,
				UpdatedAt:     t1,
			},
			{
				InfoHash:    hash2,
				ContentType: model.NewNullContentType(model.ContentTypeSoftware),
				PublishedAt: t2,
				Size:        2000000,
				CreatedAt:   t2,
				UpdatedAt:   t2,
			},
		},
	}, t1, t2
}

func TestExportRestoreRoundTripPlainAndGzip(t *testing.T) {
	t.Parallel()

	src, _, _ := sampleSource(t)
	ctx := context.Background()

	for _, useGzip := range []bool{false, true} {
		var buf bytes.Buffer

		expSummary, err := Export(ctx, src, &buf, Options{
			Gzip:            useGzip,
			IncludeContents: true,
			BatchSize:       1,
		})
		require.NoError(t, err)
		assert.Equal(t, 1, expSummary.Counts[string(RecordTypeMetadataSource)])
		assert.Equal(t, 1, expSummary.Counts[string(RecordTypeContent)])
		assert.Equal(t, 2, expSummary.Counts[string(RecordTypeTorrent)])
		assert.Equal(t, 2, expSummary.Counts[string(RecordTypeTorrentContent)])
		assert.False(t, expSummary.NextSince.IsZero())

		dst := &memoryBackend{}
		resSummary, err := Restore(ctx, &buf, dst, RestoreOptions{
			BatchSize:  1,
			Reclassify: true,
		})
		require.NoError(t, err)
		assert.Equal(t, 2, resSummary.Counts[string(RecordTypeTorrent)])
		assert.Equal(t, 2, resSummary.Counts[string(RecordTypeTorrentContent)])
		require.NotNil(t, resSummary.NextSince)
		assert.Len(t, dst.torrents, 2)
		assert.Len(t, dst.contents, 1)
		assert.Len(t, dst.reclassifyHashes, 2)
	}
}

func TestIncrementalExportSinceAndSkipContents(t *testing.T) {
	t.Parallel()

	src, _, t2 := sampleSource(t)
	ctx := context.Background()

	var buf bytes.Buffer

	summary, err := Export(ctx, src, &buf, Options{
		Since:           &t2,
		IncludeContents: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 0, summary.Counts[string(RecordTypeContent)])
	assert.Equal(t, 1, summary.Counts[string(RecordTypeTorrent)])
	assert.Equal(t, 1, summary.Counts[string(RecordTypeTorrentContent)])

	dst := &memoryBackend{}
	restoreSummary, err := Restore(ctx, &buf, dst, RestoreOptions{
		SkipContents: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, restoreSummary.Counts[string(RecordTypeTorrent)])
	assert.Equal(t, 0, restoreSummary.Counts[string(RecordTypeTorrentContent)])
	assert.Empty(t, dst.torrentContents)
}

func TestTSVRecomputationOnRecordConversion(t *testing.T) {
	t.Parallel()

	src, _, _ := sampleSource(t)
	content := ContentFromRecord(src.contents[0])
	assert.NotEmpty(t, content.Tsv)

	torrent := model.Torrent{
		InfoHash: src.torrents[0].InfoHash,
		Name:     src.torrents[0].Name,
	}
	tc := TorrentContentFromRecord(src.torrentContents[0], torrent, content)
	assert.NotEmpty(t, tc.Tsv)
}
