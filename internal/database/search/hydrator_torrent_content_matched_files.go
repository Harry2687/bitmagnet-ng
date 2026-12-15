package search

import (
	"context"
	"errors"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

const DefaultMaxMatchedFilesPerTorrent uint = 5

type matchedFileRow struct {
	model.TorrentFile
	TotalMatched uint `gorm:"column:total_matched"`
}

// HydrateTorrentContentMatchedFiles populates MatchedFiles and MatchedFilesCount
// on each returned TorrentContentResultItem for the current page using a single
// batched indexed lookup against torrent_files.
func HydrateTorrentContentMatchedFiles(terms []string, maxPerTorrent uint) query.Option {
	if len(terms) == 0 {
		return query.Options()
	}

	if maxPerTorrent == 0 {
		maxPerTorrent = DefaultMaxMatchedFilesPerTorrent
	}

	return func(b query.OptionBuilder) (query.OptionBuilder, error) {
		return b.Callback(func(ctx context.Context, cbCtx query.CallbackContext, result any) error {
			items, ok := result.([]TorrentContentResultItem)
			if !ok {
				return errors.New("invalid result type")
			}

			return hydrateMatchedFiles(ctx, cbCtx, items, terms, maxPerTorrent)
		}), nil
	}
}

func hydrateMatchedFiles(
	ctx context.Context,
	cbCtx query.CallbackContext,
	items []TorrentContentResultItem,
	terms []string,
	maxPerTorrent uint,
) error {
	if len(items) == 0 {
		return nil
	}

	seen := make(map[protocol.ID]struct{}, len(items))
	hashes := make([][]byte, 0, len(items))

	cbCtx.Lock()
	for _, item := range items {
		if _, exists := seen[item.InfoHash]; exists {
			continue
		}

		seen[item.InfoHash] = struct{}{}

		hashes = append(hashes, item.InfoHash[:])
	}
	cbCtx.Unlock()

	if len(hashes) == 0 {
		return nil
	}

	sqlQuery, args := buildMatchedFilesSQL(hashes, terms, maxPerTorrent)

	var rows []matchedFileRow

	if err := cbCtx.Query().TorrentFile.WithContext(ctx).ReadDB().UnderlyingDB().
		Raw(sqlQuery, args...).
		Find(&rows).Error; err != nil {
		return err
	}

	if len(rows) == 0 {
		return nil
	}

	type fileMatchGroup struct {
		files []model.TorrentFile
		total uint
	}

	grouped := make(map[protocol.ID]*fileMatchGroup, len(hashes))

	for _, row := range rows {
		group, ok := grouped[row.InfoHash]
		if !ok {
			group = &fileMatchGroup{
				files: make([]model.TorrentFile, 0, maxPerTorrent),
				total: row.TotalMatched,
			}
			grouped[row.InfoHash] = group
		}

		group.files = append(group.files, row.TorrentFile)
	}

	cbCtx.Lock()
	defer cbCtx.Unlock()

	for i := range items {
		if group, ok := grouped[items[i].InfoHash]; ok {
			items[i].MatchedFiles = group.files
			items[i].MatchedFilesCount = group.total
		}
	}

	return nil
}

func buildMatchedFilesSQL(hashes [][]byte, terms []string, maxPerTorrent uint) (string, []any) {
	scoreParts := make([]string, 0, len(terms))
	whereParts := make([]string, 0, len(terms))
	scoreArgs := make([]any, 0, len(terms))
	whereArgs := make([]any, 0, len(terms))

	for _, term := range terms {
		pattern := escapeLikePattern(term)
		scoreArgs = append(scoreArgs, pattern)
		whereArgs = append(whereArgs, pattern)

		scoreParts = append(scoreParts, `(CASE WHEN path ILIKE ? ESCAPE '\' THEN 1 ELSE 0 END)`)
		whereParts = append(whereParts, `path ILIKE ? ESCAPE '\'`)
	}

	sqlQuery := "WITH matched AS (" +
		"SELECT info_hash, index, path, extension, size, created_at, updated_at, " +
		"ROW_NUMBER() OVER (" +
		"PARTITION BY info_hash ORDER BY (" + strings.Join(scoreParts, " + ") + ") DESC, index ASC" +
		") AS rn, " +
		"COUNT(*) OVER (PARTITION BY info_hash) AS total_matched " +
		"FROM torrent_files " +
		"WHERE info_hash IN ? AND (" + strings.Join(whereParts, " OR ") + ")" +
		") " +
		"SELECT info_hash, index, path, extension, size, created_at, updated_at, total_matched " +
		"FROM matched WHERE rn <= ? ORDER BY info_hash, rn"

	args := make([]any, 0, len(scoreArgs)+1+len(whereArgs)+1)
	args = append(args, scoreArgs...)
	args = append(args, hashes)
	args = append(args, whereArgs...)
	args = append(args, maxPerTorrent)

	return sqlQuery, args
}
