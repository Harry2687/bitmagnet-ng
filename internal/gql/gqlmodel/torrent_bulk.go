package gqlmodel

import (
	"context"
	"fmt"

	"github.com/99designs/gqlgen/graphql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	q "github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"gorm.io/gorm/clause"
)

const (
	defaultBulkActionBatchSize    uint = 500
	defaultBulkReprocessBatchSize uint = 100
	maxSyncBulkActionRows              = 50_000
)

type TorrentBulkActionResult struct {
	AffectedCount int
}

type TorrentReprocessBySearchInput struct {
	Search              TorrentContentSearchQueryInput
	ClassifierRematch   graphql.Omittable[*bool]
	ClassifierWorkflow  graphql.Omittable[*string]
	ApisDisabled        graphql.Omittable[*bool]
	LocalSearchDisabled graphql.Omittable[*bool]
}

// ForEachMatchingTorrentInfoHashBatch streams unique info_hashes matching the
// given search input using keyset pagination on torrent_contents.info_hash so
// bulk actions remain consistent even while rows are deleted or mutated.
func ForEachMatchingTorrentInfoHashBatch(
	ctx context.Context,
	tcSearch search.TorrentContentSearch,
	input TorrentContentSearchQueryInput,
	batchSize uint,
	fn func(ctx context.Context, infoHashes []protocol.ID) error,
) (int, error) {
	if batchSize == 0 {
		batchSize = defaultBulkActionBatchSize
	}

	filterOptions, _, filterErr := buildTorrentContentFilterOptions(input, false)
	if filterErr != nil {
		return 0, filterErr
	}

	baseOptions := make([]q.Option, 0, len(filterOptions)+4)
	baseOptions = append(baseOptions, search.TorrentContentCoreJoins())
	baseOptions = append(baseOptions, filterOptions...)
	baseOptions = append(
		baseOptions,
		q.Select(clause.Expr{SQL: "torrent_contents.info_hash"}),
		q.OrderBy(search.TorrentContentOrderByInfoHash.Clauses(search.OrderDirectionAscending)...),
		q.Limit(batchSize),
	)

	var (
		lastHash      protocol.ID
		hasLastHash   bool
		affectedCount int
	)

	for {
		if err := ctx.Err(); err != nil {
			return affectedCount, err
		}

		pageOptions := make([]q.Option, 0, len(baseOptions)+1)
		pageOptions = append(pageOptions, baseOptions...)

		if hasLastHash {
			pageOptions = append(
				pageOptions,
				q.Where(search.TorrentContentInfoHashGreaterThanCriteria(lastHash)),
			)
		}

		res, err := tcSearch.TorrentContent(ctx, pageOptions...)
		if err != nil {
			return affectedCount, err
		}

		if len(res.Items) == 0 {
			break
		}

		hashes := make([]protocol.ID, 0, len(res.Items))
		seen := make(map[protocol.ID]struct{}, len(res.Items))

		for _, item := range res.Items {
			lastHash = item.InfoHash
			hasLastHash = true

			if _, dup := seen[item.InfoHash]; dup {
				continue
			}

			seen[item.InfoHash] = struct{}{}

			hashes = append(hashes, item.InfoHash)
		}

		if len(hashes) > 0 {
			if affectedCount+len(hashes) > maxSyncBulkActionRows {
				return affectedCount, fmt.Errorf(
					"bulk action exceeds maximum of %d matching torrents; narrow your search filters",
					maxSyncBulkActionRows,
				)
			}

			if err := fn(ctx, hashes); err != nil {
				return affectedCount, err
			}

			affectedCount += len(hashes)
		}

		if len(res.Items) < int(batchSize) {
			break
		}
	}

	return affectedCount, nil
}

func DeleteTorrentsBySearch(
	ctx context.Context,
	tcSearch search.TorrentContentSearch,
	blocker blocking.Manager,
	input TorrentContentSearchQueryInput,
) (TorrentBulkActionResult, error) {
	affected, err := ForEachMatchingTorrentInfoHashBatch(
		ctx,
		tcSearch,
		input,
		defaultBulkActionBatchSize,
		func(ctx context.Context, hashes []protocol.ID) error {
			return blocker.Block(ctx, hashes, false)
		},
	)
	if err != nil {
		return TorrentBulkActionResult{AffectedCount: affected}, err
	}

	if affected > 0 {
		if flushErr := blocker.Flush(ctx); flushErr != nil {
			return TorrentBulkActionResult{AffectedCount: affected}, flushErr
		}
	}

	return TorrentBulkActionResult{AffectedCount: affected}, nil
}

func PutTagsBySearch(
	ctx context.Context,
	tcSearch search.TorrentContentSearch,
	d *dao.Query,
	input TorrentContentSearchQueryInput,
	tagNames []string,
) (TorrentBulkActionResult, error) {
	if len(tagNames) == 0 {
		return TorrentBulkActionResult{}, nil
	}

	for _, tagName := range tagNames {
		if err := model.ValidateTagName(tagName); err != nil {
			return TorrentBulkActionResult{}, err
		}
	}

	affected, err := ForEachMatchingTorrentInfoHashBatch(
		ctx,
		tcSearch,
		input,
		defaultBulkActionBatchSize,
		func(ctx context.Context, hashes []protocol.ID) error {
			return d.TorrentTag.Put(ctx, hashes, tagNames)
		},
	)

	return TorrentBulkActionResult{AffectedCount: affected}, err
}

func SetTagsBySearch(
	ctx context.Context,
	tcSearch search.TorrentContentSearch,
	d *dao.Query,
	input TorrentContentSearchQueryInput,
	tagNames []string,
) (TorrentBulkActionResult, error) {
	for _, tagName := range tagNames {
		if err := model.ValidateTagName(tagName); err != nil {
			return TorrentBulkActionResult{}, err
		}
	}

	affected, err := ForEachMatchingTorrentInfoHashBatch(
		ctx,
		tcSearch,
		input,
		defaultBulkActionBatchSize,
		func(ctx context.Context, hashes []protocol.ID) error {
			return d.TorrentTag.Set(ctx, hashes, tagNames)
		},
	)

	return TorrentBulkActionResult{AffectedCount: affected}, err
}

func DeleteTagsBySearch(
	ctx context.Context,
	tcSearch search.TorrentContentSearch,
	d *dao.Query,
	input TorrentContentSearchQueryInput,
	tagNames []string,
) (TorrentBulkActionResult, error) {
	if len(tagNames) == 0 {
		return TorrentBulkActionResult{}, nil
	}

	affected, err := ForEachMatchingTorrentInfoHashBatch(
		ctx,
		tcSearch,
		input,
		defaultBulkActionBatchSize,
		func(ctx context.Context, hashes []protocol.ID) error {
			return d.TorrentTag.Delete(ctx, hashes, tagNames)
		},
	)

	return TorrentBulkActionResult{AffectedCount: affected}, err
}

func ReprocessTorrentsBySearch(
	ctx context.Context,
	tcSearch search.TorrentContentSearch,
	d *dao.Query,
	input TorrentReprocessBySearchInput,
) (TorrentBulkActionResult, error) {
	baseParams := processor.MessageParams{
		ClassifierFlags: make(classifier.Flags),
	}

	if w, ok := input.ClassifierWorkflow.ValueOK(); ok && w != nil {
		baseParams.ClassifierWorkflow = *w
	}

	if rematch, ok := input.ClassifierRematch.ValueOK(); ok && rematch != nil && *rematch {
		baseParams.ClassifyMode = processor.ClassifyModeRematch
	}

	priority := 10

	if apisDisabled, ok := input.ApisDisabled.ValueOK(); ok && apisDisabled != nil {
		baseParams.ClassifierFlags["apis_enabled"] = !*apisDisabled

		if *apisDisabled {
			priority = 4
		}
	}

	if localSearchDisabled, ok := input.LocalSearchDisabled.ValueOK(); ok && localSearchDisabled != nil {
		baseParams.ClassifierFlags["local_search_enabled"] = !*localSearchDisabled
	}

	affected, err := ForEachMatchingTorrentInfoHashBatch(
		ctx,
		tcSearch,
		input.Search,
		defaultBulkReprocessBatchSize,
		func(ctx context.Context, hashes []protocol.ID) error {
			params := baseParams
			params.InfoHashes = hashes

			job, jobErr := processor.NewQueueJob(params, model.QueueJobPriority(priority))
			if jobErr != nil {
				return jobErr
			}

			return d.QueueJob.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&job)
		},
	)

	return TorrentBulkActionResult{AffectedCount: affected}, err
}
