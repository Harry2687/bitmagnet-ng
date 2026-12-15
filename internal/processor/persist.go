package processor

import (
	"bytes"
	"context"
	"database/sql/driver"
	"sort"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/slice"
	"gorm.io/gorm/clause"
)

type persistPayload struct {
	torrentContents  []model.TorrentContent
	deleteIDs        []string
	deleteInfoHashes []protocol.ID
	addTags          map[protocol.ID]map[string]struct{}
}

func (c processor) persist(ctx context.Context, payload persistPayload) error {
	contentsMap := make(map[model.ContentRef]struct{}, len(payload.torrentContents))
	contentsPtr := make([]*model.Content, 0, len(payload.torrentContents))
	torrentContentsPtr := make([]*model.TorrentContent, 0, len(payload.torrentContents))
	torrentTagsPtr := make([]*model.TorrentTag, 0, len(payload.addTags))

	for _, tc := range payload.torrentContents {
		tcCopy := tc
		tcCopy.Torrent = model.Torrent{}

		if tcCopy.ContentID.Valid && tcCopy.Content.CreatedAt.IsZero() {
			contentRef := tcCopy.Content.Ref()
			if _, ok := contentsMap[contentRef]; !ok {
				contentsMap[contentRef] = struct{}{}
				contentCopy := tcCopy.Content
				contentsPtr = append(contentsPtr, &contentCopy)
			}
		}

		tcCopy.Content = model.Content{}
		torrentContentsPtr = append(torrentContentsPtr, &tcCopy)
	}

	for infoHash, tags := range payload.addTags {
		for tag := range tags {
			torrentTagsPtr = append(torrentTagsPtr, &model.TorrentTag{
				InfoHash: infoHash,
				Name:     tag,
			})
		}
	}

	sort.Slice(contentsPtr, func(i, j int) bool {
		if contentsPtr[i].Type != contentsPtr[j].Type {
			return contentsPtr[i].Type < contentsPtr[j].Type
		}

		if contentsPtr[i].Source != contentsPtr[j].Source {
			return contentsPtr[i].Source < contentsPtr[j].Source
		}

		return contentsPtr[i].ID < contentsPtr[j].ID
	})

	sort.Slice(torrentContentsPtr, func(i, j int) bool {
		return bytes.Compare(torrentContentsPtr[i].InfoHash[:], torrentContentsPtr[j].InfoHash[:]) < 0
	})

	sort.Slice(torrentTagsPtr, func(i, j int) bool {
		if cmp := bytes.Compare(torrentTagsPtr[i].InfoHash[:], torrentTagsPtr[j].InfoHash[:]); cmp != 0 {
			return cmp < 0
		}

		return torrentTagsPtr[i].Name < torrentTagsPtr[j].Name
	})

	deleteHashes := slicesCopySorted(payload.deleteInfoHashes)

	txErr := c.dao.Transaction(func(tx *dao.Query) error {
		if len(contentsPtr) > 0 {
			if createContentErr := tx.Content.WithContext(ctx).Clauses(
				clause.OnConflict{
					UpdateAll: true,
				}).CreateInBatches(contentsPtr, 100); createContentErr != nil {
				return createContentErr
			}
		}

		if len(payload.deleteIDs) > 0 {
			if _, deleteErr := tx.TorrentContent.WithContext(ctx).Where(
				c.dao.TorrentContent.ID.In(payload.deleteIDs...),
			).Delete(); deleteErr != nil {
				return deleteErr
			}
		}

		if len(torrentContentsPtr) > 0 || len(torrentTagsPtr) > 0 {
			surviving, filterErr := lockSurvivingTorrentHashes(ctx, tx, torrentContentsPtr, torrentTagsPtr)
			if filterErr != nil {
				return filterErr
			}

			torrentContentsPtr = filterTorrentContentsBySurviving(torrentContentsPtr, surviving)
			torrentTagsPtr = filterTorrentTagsBySurviving(torrentTagsPtr, surviving)
		}

		if len(torrentContentsPtr) > 0 {
			if createErr := tx.TorrentContent.WithContext(ctx).Clauses(
				clause.OnConflict{
					UpdateAll: true,
				},
			).CreateInBatches(torrentContentsPtr, 100); createErr != nil {
				return createErr
			}
		}

		if len(torrentTagsPtr) > 0 {
			if createErr := tx.TorrentTag.WithContext(ctx).Clauses(
				clause.OnConflict{
					DoNothing: true,
				},
			).CreateInBatches(torrentTagsPtr, 100); createErr != nil {
				return createErr
			}
		}

		if len(deleteHashes) > 0 {
			valuers := slice.Map(deleteHashes, func(infoHash protocol.ID) driver.Valuer {
				return infoHash
			})

			if _, deleteErr := tx.Torrent.WithContext(ctx).Where(
				c.dao.Torrent.InfoHash.In(valuers...),
			).Delete(); deleteErr != nil {
				return deleteErr
			}
		}

		return nil
	})
	if txErr != nil {
		return txErr
	}

	if len(deleteHashes) > 0 && c.blockingManager != nil {
		return c.blockingManager.Block(ctx, deleteHashes, false)
	}

	return nil
}

func slicesCopySorted(hashes []protocol.ID) []protocol.ID {
	if len(hashes) == 0 {
		return nil
	}

	out := make([]protocol.ID, len(hashes))
	copy(out, hashes)
	sort.Slice(out, func(i, j int) bool {
		return bytes.Compare(out[i][:], out[j][:]) < 0
	})

	return out
}

func lockSurvivingTorrentHashes(
	ctx context.Context,
	tx *dao.Query,
	tcs []*model.TorrentContent,
	tags []*model.TorrentTag,
) (map[protocol.ID]struct{}, error) {
	seen := make(map[protocol.ID]struct{}, len(tcs)+len(tags))
	hashes := make([]protocol.ID, 0, len(tcs)+len(tags))

	for _, tc := range tcs {
		if _, ok := seen[tc.InfoHash]; !ok {
			seen[tc.InfoHash] = struct{}{}

			hashes = append(hashes, tc.InfoHash)
		}
	}

	for _, tag := range tags {
		if _, ok := seen[tag.InfoHash]; !ok {
			seen[tag.InfoHash] = struct{}{}

			hashes = append(hashes, tag.InfoHash)
		}
	}

	if len(hashes) == 0 {
		return map[protocol.ID]struct{}{}, nil
	}

	sort.Slice(hashes, func(i, j int) bool {
		return bytes.Compare(hashes[i][:], hashes[j][:]) < 0
	})

	valuers := make([]driver.Valuer, 0, len(hashes))
	for _, h := range hashes {
		valuers = append(valuers, h)
	}

	existing, err := tx.Torrent.WithContext(ctx).
		Select(tx.Torrent.InfoHash).
		Where(tx.Torrent.InfoHash.In(valuers...)).
		Order(tx.Torrent.InfoHash).
		Clauses(clause.Locking{
			Strength: clause.LockingStrengthShare,
			Options:  clause.LockingOptionsSkipLocked,
		}).
		Find()
	if err != nil {
		return nil, err
	}

	surviving := make(map[protocol.ID]struct{}, len(existing))
	for _, t := range existing {
		surviving[t.InfoHash] = struct{}{}
	}

	return surviving, nil
}

func filterTorrentContentsBySurviving(
	tcs []*model.TorrentContent,
	surviving map[protocol.ID]struct{},
) []*model.TorrentContent {
	if len(tcs) == 0 {
		return nil
	}

	filtered := make([]*model.TorrentContent, 0, len(tcs))

	for _, tc := range tcs {
		if _, ok := surviving[tc.InfoHash]; ok {
			filtered = append(filtered, tc)
		}
	}

	return filtered
}

func filterTorrentTagsBySurviving(
	tags []*model.TorrentTag,
	surviving map[protocol.ID]struct{},
) []*model.TorrentTag {
	if len(tags) == 0 {
		return nil
	}

	filtered := make([]*model.TorrentTag, 0, len(tags))

	for _, tag := range tags {
		if _, ok := surviving[tag.InfoHash]; ok {
			filtered = append(filtered, tag)
		}
	}

	return filtered
}
