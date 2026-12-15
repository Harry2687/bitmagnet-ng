package export

import (
	"context"
	"database/sql"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GormBackend implements both Source and Sink against PostgreSQL using GORM/DAO.
type GormBackend struct {
	db  *gorm.DB
	dao *dao.Query
}

func NewGormBackend(db *gorm.DB, q *dao.Query) *GormBackend {
	return &GormBackend{
		db:  db,
		dao: q,
	}
}

func (b *GormBackend) ListMetadataSources(ctx context.Context) ([]model.MetadataSource, error) {
	var rows []model.MetadataSource
	if err := b.db.WithContext(ctx).Order("key ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (b *GormBackend) ListContentCollections(
	ctx context.Context,
	since *time.Time,
) ([]model.ContentCollection, error) {
	q := b.db.WithContext(ctx).Model(&model.ContentCollection{})
	if since != nil {
		q = q.Where("updated_at >= ?", *since)
	}

	var rows []model.ContentCollection
	if err := q.Order("type ASC, source ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (b *GormBackend) ListContentBatch(
	ctx context.Context,
	since *time.Time,
	cursor ContentCursor,
	limit int,
) ([]ContentRecord, ContentCursor, error) {
	q := b.db.WithContext(ctx).
		Preload("Attributes").
		Preload("Collections").
		Model(&model.Content{})

	if since != nil {
		q = q.Where("updated_at >= ?", *since)
	}

	if cursor.HasCursor {
		q = q.Where(
			"(updated_at > ?) OR (updated_at = ? AND (type, source, id) > (?, ?, ?))",
			cursor.UpdatedAt,
			cursor.UpdatedAt,
			cursor.Type,
			cursor.Source,
			cursor.ID,
		)
	}

	var rows []model.Content
	if err := q.Order("updated_at ASC, type ASC, source ASC, id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, ContentCursor{}, err
	}

	if len(rows) == 0 {
		return nil, ContentCursor{}, nil
	}

	records := make([]ContentRecord, 0, len(rows))

	for _, c := range rows {
		attrs := make([]ContentAttributeItem, 0, len(c.Attributes))
		for _, a := range c.Attributes {
			attrs = append(attrs, ContentAttributeItem{
				Source:    a.Source,
				Key:       a.Key,
				Value:     a.Value,
				CreatedAt: a.CreatedAt,
				UpdatedAt: a.UpdatedAt,
			})
		}

		refs := make([]ContentCollectionRef, 0, len(c.Collections))
		for _, col := range c.Collections {
			refs = append(refs, ContentCollectionRef{
				Type:   col.Type,
				Source: col.Source,
				ID:     col.ID,
			})
		}

		records = append(records, ContentRecord{
			Type:             c.Type,
			Source:           c.Source,
			ID:               c.ID,
			Title:            c.Title,
			ReleaseDate:      c.ReleaseDate,
			ReleaseYear:      c.ReleaseYear,
			Adult:            c.Adult,
			OriginalLanguage: c.OriginalLanguage,
			OriginalTitle:    c.OriginalTitle,
			Overview:         c.Overview,
			Runtime:          c.Runtime,
			Popularity:       c.Popularity,
			VoteAverage:      c.VoteAverage,
			VoteCount:        c.VoteCount,
			CreatedAt:        c.CreatedAt,
			UpdatedAt:        c.UpdatedAt,
			Attributes:       attrs,
			CollectionRefs:   refs,
		})
	}

	last := rows[len(rows)-1]
	nextCursor := ContentCursor{
		UpdatedAt: last.UpdatedAt,
		Type:      last.Type,
		Source:    last.Source,
		ID:        last.ID,
		HasCursor: true,
	}

	return records, nextCursor, nil
}

func (b *GormBackend) ListTorrentSources(ctx context.Context) ([]model.TorrentSource, error) {
	var rows []model.TorrentSource
	if err := b.db.WithContext(ctx).Order("key ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (b *GormBackend) ListTorrentBatch(
	ctx context.Context,
	since *time.Time,
	includePieces bool,
	cursor TorrentCursor,
	limit int,
) ([]TorrentRecord, TorrentCursor, error) {
	q := b.db.WithContext(ctx).
		Preload("Files").
		Preload("Sources").
		Preload("Hint").
		Preload("Tags").
		Model(&model.Torrent{})

	if includePieces {
		q = q.Preload("Pieces")
	}

	if since != nil {
		q = q.Where("updated_at >= ?", *since)
	}

	if cursor.HasCursor {
		q = q.Where(
			"(updated_at > ?) OR (updated_at = ? AND info_hash > ?)",
			cursor.UpdatedAt,
			cursor.UpdatedAt,
			cursor.InfoHash,
		)
	}

	var rows []model.Torrent
	if err := q.Order("updated_at ASC, info_hash ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, TorrentCursor{}, err
	}

	if len(rows) == 0 {
		return nil, TorrentCursor{}, nil
	}

	records := make([]TorrentRecord, 0, len(rows))

	for _, t := range rows {
		rec := TorrentRecord{
			InfoHash:    t.InfoHash,
			Name:        t.Name,
			Size:        t.Size,
			Private:     t.Private,
			FilesStatus: t.FilesStatus,
			FilesCount:  t.FilesCount,
			CreatedAt:   t.CreatedAt,
			UpdatedAt:   t.UpdatedAt,
		}

		if len(t.Files) > 0 {
			rec.Files = make([]TorrentFileRecord, 0, len(t.Files))
			for _, f := range t.Files {
				rec.Files = append(rec.Files, TorrentFileRecord{
					Index:     f.Index,
					Path:      f.Path,
					Size:      f.Size,
					CreatedAt: f.CreatedAt,
					UpdatedAt: f.UpdatedAt,
				})
			}
		}

		if len(t.Sources) > 0 {
			rec.Sources = make([]TorrentSourceLink, 0, len(t.Sources))

			for _, s := range t.Sources {
				link := TorrentSourceLink{
					Source:    s.Source,
					ImportID:  s.ImportID,
					Seeders:   s.Seeders,
					Leechers:  s.Leechers,
					CreatedAt: s.CreatedAt,
					UpdatedAt: s.UpdatedAt,
				}

				if s.PublishedAt.Valid {
					pt := s.PublishedAt.Time
					link.PublishedAt = &pt
				}

				rec.Sources = append(rec.Sources, link)
			}
		}

		if !t.Hint.IsNil() {
			rec.Hint = &TorrentHintRecord{
				ContentType:     t.Hint.ContentType,
				ContentSource:   t.Hint.ContentSource,
				ContentID:       t.Hint.ContentID,
				Title:           t.Hint.Title,
				ReleaseYear:     t.Hint.ReleaseYear,
				Languages:       t.Hint.Languages,
				Episodes:        t.Hint.Episodes,
				VideoResolution: t.Hint.VideoResolution,
				VideoSource:     t.Hint.VideoSource,
				VideoCodec:      t.Hint.VideoCodec,
				Video3D:         t.Hint.Video3D,
				VideoModifier:   t.Hint.VideoModifier,
				ReleaseGroup:    t.Hint.ReleaseGroup,
				CreatedAt:       t.Hint.CreatedAt,
				UpdatedAt:       t.Hint.UpdatedAt,
			}
		}

		if len(t.Tags) > 0 {
			rec.Tags = make([]string, 0, len(t.Tags))
			for _, tg := range t.Tags {
				rec.Tags = append(rec.Tags, tg.Name)
			}
		}

		if includePieces && len(t.Pieces.Pieces) > 0 {
			rec.Pieces = &TorrentPiecesRecord{
				PieceLength: t.Pieces.PieceLength,
				Pieces:      t.Pieces.Pieces,
				CreatedAt:   t.Pieces.CreatedAt,
			}
		}

		records = append(records, rec)
	}

	last := rows[len(rows)-1]
	nextCursor := TorrentCursor{
		UpdatedAt: last.UpdatedAt,
		InfoHash:  last.InfoHash,
		HasCursor: true,
	}

	return records, nextCursor, nil
}

func (b *GormBackend) ListTorrentContentBatch(
	ctx context.Context,
	since *time.Time,
	cursor TorrentContentCursor,
	limit int,
) ([]TorrentContentRecord, TorrentContentCursor, error) {
	q := b.db.WithContext(ctx).Model(&model.TorrentContent{})
	if since != nil {
		q = q.Where("updated_at >= ?", *since)
	}

	if cursor.HasCursor {
		q = q.Where(
			"(updated_at > ?) OR (updated_at = ? AND id > ?)",
			cursor.UpdatedAt,
			cursor.UpdatedAt,
			cursor.ID,
		)
	}

	var rows []model.TorrentContent
	if err := q.Order("updated_at ASC, id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, TorrentContentCursor{}, err
	}

	if len(rows) == 0 {
		return nil, TorrentContentCursor{}, nil
	}

	records := make([]TorrentContentRecord, 0, len(rows))
	for _, tc := range rows {
		records = append(records, TorrentContentRecord{
			InfoHash:        tc.InfoHash,
			ContentType:     tc.ContentType,
			ContentSource:   tc.ContentSource,
			ContentID:       tc.ContentID,
			Languages:       tc.Languages,
			Episodes:        tc.Episodes,
			VideoResolution: tc.VideoResolution,
			VideoSource:     tc.VideoSource,
			VideoCodec:      tc.VideoCodec,
			Video3D:         tc.Video3D,
			VideoModifier:   tc.VideoModifier,
			ReleaseGroup:    tc.ReleaseGroup,
			Seeders:         tc.Seeders,
			Leechers:        tc.Leechers,
			PublishedAt:     tc.PublishedAt,
			Size:            tc.Size,
			FilesCount:      tc.FilesCount,
			CreatedAt:       tc.CreatedAt,
			UpdatedAt:       tc.UpdatedAt,
		})
	}

	last := rows[len(rows)-1]
	nextCursor := TorrentContentCursor{
		UpdatedAt: last.UpdatedAt,
		ID:        last.ID,
		HasCursor: true,
	}

	return records, nextCursor, nil
}

func (b *GormBackend) UpsertMetadataSources(ctx context.Context, items []model.MetadataSource) error {
	if len(items) == 0 {
		return nil
	}

	return b.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoNothing: true,
	}).CreateInBatches(items, 100).Error
}

func (b *GormBackend) UpsertContentCollections(ctx context.Context, items []model.ContentCollection) error {
	if len(items) == 0 {
		return nil
	}

	return b.db.WithContext(ctx).Clauses(clause.OnConflict{
		UpdateAll: true,
	}).CreateInBatches(items, 100).Error
}

func (b *GormBackend) UpsertContents(ctx context.Context, items []ContentRecord) error {
	if len(items) == 0 {
		return nil
	}

	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		contents := make([]model.Content, 0, len(items))
		attrs := make([]model.ContentAttribute, 0)
		joins := make([]model.ContentCollectionContent, 0)

		for _, rec := range items {
			c := ContentFromRecord(rec)
			contents = append(contents, c)

			for _, a := range rec.Attributes {
				attrs = append(attrs, model.ContentAttribute{
					ContentType:   rec.Type,
					ContentSource: rec.Source,
					ContentID:     rec.ID,
					Source:        a.Source,
					Key:           a.Key,
					Value:         a.Value,
					CreatedAt:     a.CreatedAt,
					UpdatedAt:     a.UpdatedAt,
				})
			}

			for _, ref := range rec.CollectionRefs {
				joins = append(joins, model.ContentCollectionContent{
					ContentType:             rec.Type,
					ContentSource:           rec.Source,
					ContentID:               rec.ID,
					ContentCollectionType:   ref.Type,
					ContentCollectionSource: ref.Source,
					ContentCollectionID:     ref.ID,
				})
			}
		}

		if err := tx.Omit("Collections", "Attributes", "MetadataSource").
			Clauses(clause.OnConflict{UpdateAll: true}).
			CreateInBatches(contents, 100).Error; err != nil {
			return err
		}

		if len(attrs) > 0 {
			if err := tx.Omit("MetadataSource").
				Clauses(clause.OnConflict{UpdateAll: true}).
				CreateInBatches(attrs, 100).Error; err != nil {
				return err
			}
		}

		if len(joins) > 0 {
			if err := tx.Omit("Content", "Collection").
				Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(joins, 100).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (b *GormBackend) UpsertTorrentSources(ctx context.Context, items []model.TorrentSource) error {
	if len(items) == 0 {
		return nil
	}

	return b.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoNothing: true,
	}).CreateInBatches(items, 100).Error
}

func (b *GormBackend) UpsertTorrents(ctx context.Context, items []TorrentRecord) error {
	if len(items) == 0 {
		return nil
	}

	return b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		torrents := make([]model.Torrent, 0, len(items))
		files := make([]model.TorrentFile, 0)
		sources := make([]model.TorrentsTorrentSource, 0)
		hints := make([]model.TorrentHint, 0)
		tags := make([]model.TorrentTag, 0)
		pieces := make([]model.TorrentPieces, 0)

		for _, rec := range items {
			torrents = append(torrents, model.Torrent{
				InfoHash:    rec.InfoHash,
				Name:        rec.Name,
				Size:        rec.Size,
				Private:     rec.Private,
				FilesStatus: rec.FilesStatus,
				FilesCount:  rec.FilesCount,
				CreatedAt:   rec.CreatedAt,
				UpdatedAt:   rec.UpdatedAt,
			})

			for _, f := range rec.Files {
				files = append(files, model.TorrentFile{
					InfoHash:  rec.InfoHash,
					Index:     f.Index,
					Path:      f.Path,
					Size:      f.Size,
					CreatedAt: f.CreatedAt,
					UpdatedAt: f.UpdatedAt,
				})
			}

			for _, s := range rec.Sources {
				var pub sql.NullTime
				if s.PublishedAt != nil {
					pub = sql.NullTime{Time: *s.PublishedAt, Valid: true}
				}

				sources = append(sources, model.TorrentsTorrentSource{
					Source:      s.Source,
					InfoHash:    rec.InfoHash,
					ImportID:    s.ImportID,
					Seeders:     s.Seeders,
					Leechers:    s.Leechers,
					PublishedAt: pub,
					CreatedAt:   s.CreatedAt,
					UpdatedAt:   s.UpdatedAt,
				})
			}

			if rec.Hint != nil {
				hints = append(hints, model.TorrentHint{
					InfoHash:        rec.InfoHash,
					ContentType:     rec.Hint.ContentType,
					ContentSource:   rec.Hint.ContentSource,
					ContentID:       rec.Hint.ContentID,
					Title:           rec.Hint.Title,
					ReleaseYear:     rec.Hint.ReleaseYear,
					Languages:       rec.Hint.Languages,
					Episodes:        rec.Hint.Episodes,
					VideoResolution: rec.Hint.VideoResolution,
					VideoSource:     rec.Hint.VideoSource,
					VideoCodec:      rec.Hint.VideoCodec,
					Video3D:         rec.Hint.Video3D,
					VideoModifier:   rec.Hint.VideoModifier,
					ReleaseGroup:    rec.Hint.ReleaseGroup,
					CreatedAt:       rec.Hint.CreatedAt,
					UpdatedAt:       rec.Hint.UpdatedAt,
				})
			}

			for _, tg := range rec.Tags {
				tags = append(tags, model.TorrentTag{
					InfoHash: rec.InfoHash,
					Name:     tg,
				})
			}

			if rec.Pieces != nil && len(rec.Pieces.Pieces) > 0 {
				pieces = append(pieces, model.TorrentPieces{
					InfoHash:    rec.InfoHash,
					PieceLength: rec.Pieces.PieceLength,
					Pieces:      rec.Pieces.Pieces,
					CreatedAt:   rec.Pieces.CreatedAt,
				})
			}
		}

		if err := tx.Omit("Hint", "Contents", "Sources", "Files", "Pieces", "Tags").
			Clauses(clause.OnConflict{UpdateAll: true}).
			CreateInBatches(torrents, 100).Error; err != nil {
			return err
		}

		if len(files) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(files, 100).Error; err != nil {
				return err
			}
		}

		if len(sources) > 0 {
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).
				CreateInBatches(sources, 100).Error; err != nil {
				return err
			}
		}

		if len(hints) > 0 {
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).
				CreateInBatches(hints, 100).Error; err != nil {
				return err
			}
		}

		if len(tags) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(tags, 100).Error; err != nil {
				return err
			}
		}

		if len(pieces) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				CreateInBatches(pieces, 100).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

func (b *GormBackend) UpsertTorrentContents(ctx context.Context, items []TorrentContentRecord) error {
	if len(items) == 0 {
		return nil
	}

	hashes := make([]protocol.ID, 0, len(items))
	for _, item := range items {
		hashes = append(hashes, item.InfoHash)
	}

	var torrents []model.Torrent
	if err := b.db.WithContext(ctx).
		Preload("Files").
		Where("info_hash IN ?", hashes).
		Find(&torrents).
		Error; err != nil {
		return err
	}

	torrentMap := make(map[protocol.ID]model.Torrent, len(torrents))
	for _, t := range torrents {
		torrentMap[t.InfoHash] = t
	}

	rows := make([]model.TorrentContent, 0, len(items))

	for _, rec := range items {
		tc := TorrentContentFromRecord(rec, torrentMap[rec.InfoHash], model.Content{})

		if rec.ContentID.Valid && rec.ContentType.Valid && rec.ContentSource.Valid {
			var content model.Content
			if err := b.db.WithContext(ctx).
				Where(
					"type = ? AND source = ? AND id = ?",
					rec.ContentType.ContentType,
					rec.ContentSource.String,
					rec.ContentID.String,
				).
				First(&content).Error; err == nil {
				tc = TorrentContentFromRecord(rec, torrentMap[rec.InfoHash], content)
			}
		}

		rows = append(rows, tc)
	}

	return b.db.WithContext(ctx).
		Omit("Torrent", "Content").
		Clauses(clause.OnConflict{UpdateAll: true}).
		CreateInBatches(rows, 100).Error
}

func (b *GormBackend) EnqueueReclassify(ctx context.Context, hashes []protocol.ID) error {
	if len(hashes) == 0 {
		return nil
	}

	job, err := processor.NewQueueJob(processor.MessageParams{
		InfoHashes: hashes,
	}, model.QueueJobPriority(20))
	if err != nil {
		return err
	}

	return b.dao.QueueJob.WithContext(ctx).Clauses(clause.OnConflict{
		DoNothing: true,
	}).Create(&job)
}

// ContentFromRecord constructs a model.Content and recomputes its full-text search TSVector.
func ContentFromRecord(rec ContentRecord) model.Content {
	attrs := make([]model.ContentAttribute, 0, len(rec.Attributes))
	for _, a := range rec.Attributes {
		attrs = append(attrs, model.ContentAttribute{
			ContentType:   rec.Type,
			ContentSource: rec.Source,
			ContentID:     rec.ID,
			Source:        a.Source,
			Key:           a.Key,
			Value:         a.Value,
			CreatedAt:     a.CreatedAt,
			UpdatedAt:     a.UpdatedAt,
		})
	}

	c := model.Content{
		Type:             rec.Type,
		Source:           rec.Source,
		ID:               rec.ID,
		Title:            rec.Title,
		ReleaseDate:      rec.ReleaseDate,
		ReleaseYear:      rec.ReleaseYear,
		Adult:            rec.Adult,
		OriginalLanguage: rec.OriginalLanguage,
		OriginalTitle:    rec.OriginalTitle,
		Overview:         rec.Overview,
		Runtime:          rec.Runtime,
		Popularity:       rec.Popularity,
		VoteAverage:      rec.VoteAverage,
		VoteCount:        rec.VoteCount,
		CreatedAt:        rec.CreatedAt,
		UpdatedAt:        rec.UpdatedAt,
		Attributes:       attrs,
	}
	c.UpdateTsv()

	return c
}

// TorrentContentFromRecord constructs a model.TorrentContent and recomputes its TSVector.
func TorrentContentFromRecord(
	rec TorrentContentRecord,
	torrent model.Torrent,
	content model.Content,
) model.TorrentContent {
	tc := model.TorrentContent{
		InfoHash:        rec.InfoHash,
		ContentType:     rec.ContentType,
		ContentSource:   rec.ContentSource,
		ContentID:       rec.ContentID,
		Languages:       rec.Languages,
		Episodes:        rec.Episodes,
		VideoResolution: rec.VideoResolution,
		VideoSource:     rec.VideoSource,
		VideoCodec:      rec.VideoCodec,
		Video3D:         rec.Video3D,
		VideoModifier:   rec.VideoModifier,
		ReleaseGroup:    rec.ReleaseGroup,
		Seeders:         rec.Seeders,
		Leechers:        rec.Leechers,
		PublishedAt:     rec.PublishedAt,
		Size:            rec.Size,
		FilesCount:      rec.FilesCount,
		CreatedAt:       rec.CreatedAt,
		UpdatedAt:       rec.UpdatedAt,
		Torrent:         torrent,
		Content:         content,
	}
	tc.UpdateTsv()

	return tc
}
