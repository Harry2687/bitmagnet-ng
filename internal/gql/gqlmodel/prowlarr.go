package gqlmodel

import (
	"context"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/prowlarr"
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
	Syncing             bool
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
	Started        bool
	AlreadyRunning bool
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
		Syncing:             st.Syncing,
		Indexers:            indexers,
	}, nil
}

func (m ProwlarrMutation) SyncNow(_ context.Context, indexerID *int) (ProwlarrSyncResult, error) {
	res, err := m.Prowlarr.TriggerSync(indexerID)
	if err != nil {
		return ProwlarrSyncResult{}, err
	}

	return ProwlarrSyncResult{
		Started:        res.Started,
		AlreadyRunning: res.AlreadyRunning,
		Errors:         []string{},
	}, nil
}
