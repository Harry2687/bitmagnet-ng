package gqlmodel

import (
	"context"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/prowlarr"
)

type ProwlarrQuery struct {
	Prowlarr prowlarr.Service
}

type ProwlarrMutation struct {
	Prowlarr prowlarr.Service
}

type ProwlarrStatus struct {
	Enabled             bool
	Configured          bool
	URL                 string
	PollIntervalSeconds int
	Indexers            []ProwlarrIndexerState
}

type ProwlarrIndexerState struct {
	IndexerID     int
	Name          string
	Slug          string
	LastGUID      *string
	LastPubDate   *time.Time
	LastSyncedAt  *time.Time
	LastError     *string
	LastItemCount int
	TotalImported int
	UpdatedAt     time.Time
}

type ProwlarrSyncResult struct {
	IndexersSynced int
	IndexersFailed int
	ItemsFound     int
	Imported       int
	Failed         int
	Errors         []string
}

func (q ProwlarrQuery) Status(ctx context.Context) (ProwlarrStatus, error) {
	st, err := q.Prowlarr.Status(ctx)
	if err != nil {
		return ProwlarrStatus{}, err
	}

	indexers := make([]ProwlarrIndexerState, 0, len(st.Indexers))
	for _, idx := range st.Indexers {
		indexers = append(indexers, ProwlarrIndexerState{
			IndexerID:     idx.IndexerID,
			Name:          idx.Name,
			Slug:          idx.Slug,
			LastGUID:      idx.LastGUID,
			LastPubDate:   idx.LastPubDate,
			LastSyncedAt:  idx.LastSyncedAt,
			LastError:     idx.LastError,
			LastItemCount: idx.LastItemCount,
			TotalImported: idx.TotalImported,
			UpdatedAt:     idx.UpdatedAt,
		})
	}

	return ProwlarrStatus{
		Enabled:             st.Enabled,
		Configured:          st.Configured,
		URL:                 st.URL,
		PollIntervalSeconds: st.PollIntervalSeconds,
		Indexers:            indexers,
	}, nil
}

func (m ProwlarrMutation) SyncNow(ctx context.Context, indexerID *int) (ProwlarrSyncResult, error) {
	var (
		res prowlarr.SyncResult
		err error
	)

	if indexerID != nil {
		res, err = m.Prowlarr.SyncIndexer(ctx, *indexerID)
	} else {
		res, err = m.Prowlarr.SyncAll(ctx)
	}

	if err != nil {
		return ProwlarrSyncResult{}, err
	}

	return ProwlarrSyncResult{
		IndexersSynced: res.IndexersSynced,
		IndexersFailed: res.IndexersFailed,
		ItemsFound:     res.ItemsFound,
		Imported:       res.Imported,
		Failed:         res.Failed,
		Errors:         res.Errors,
	}, nil
}
