package export

import (
	"context"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

// ContentCursor tracks keyset pagination over content (updated_at, type, source, id).
type ContentCursor struct {
	UpdatedAt time.Time
	Type      model.ContentType
	Source    string
	ID        string
	HasCursor bool
}

// TorrentCursor tracks keyset pagination over torrents (updated_at, info_hash).
type TorrentCursor struct {
	UpdatedAt time.Time
	InfoHash  protocol.ID
	HasCursor bool
}

// TorrentContentCursor tracks keyset pagination over torrent_contents (updated_at, id).
type TorrentContentCursor struct {
	UpdatedAt time.Time
	ID        string
	HasCursor bool
}

// Source reads catalog tables in deterministic, cursor-paginated batches for export.
// Auth tables, queue jobs, RSS feed credentials, and private key_values are intentionally excluded.
type Source interface {
	ListMetadataSources(ctx context.Context) ([]model.MetadataSource, error)
	ListContentCollections(ctx context.Context, since *time.Time) ([]model.ContentCollection, error)
	ListContentBatch(
		ctx context.Context,
		since *time.Time,
		cursor ContentCursor,
		limit int,
	) ([]ContentRecord, ContentCursor, error)
	ListTorrentSources(ctx context.Context) ([]model.TorrentSource, error)
	ListTorrentBatch(
		ctx context.Context,
		since *time.Time,
		includePieces bool,
		cursor TorrentCursor,
		limit int,
	) ([]TorrentRecord, TorrentCursor, error)
	ListTorrentContentBatch(
		ctx context.Context,
		since *time.Time,
		cursor TorrentContentCursor,
		limit int,
	) ([]TorrentContentRecord, TorrentContentCursor, error)
}

// Sink persists imported catalog records idempotently in batches.
type Sink interface {
	UpsertMetadataSources(ctx context.Context, items []model.MetadataSource) error
	UpsertContentCollections(ctx context.Context, items []model.ContentCollection) error
	UpsertContents(ctx context.Context, items []ContentRecord) error
	UpsertTorrentSources(ctx context.Context, items []model.TorrentSource) error
	UpsertTorrents(ctx context.Context, items []TorrentRecord) error
	UpsertTorrentContents(ctx context.Context, items []TorrentContentRecord) error
	EnqueueReclassify(ctx context.Context, hashes []protocol.ID) error
}
