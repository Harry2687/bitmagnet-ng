package prowlarr

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrIndexerStateNotFound = errors.New("prowlarr indexer state not found")

// IndexerState tracks incremental crawl progress for a single Prowlarr indexer.
type IndexerState struct {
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

// Store persists Prowlarr per-indexer incremental sync state.
type Store interface {
	List(ctx context.Context) ([]IndexerState, error)
	Get(ctx context.Context, indexerID int) (IndexerState, error)
	Upsert(ctx context.Context, state IndexerState) error
}

type indexerStateRow struct {
	IndexerID     int        `gorm:"column:indexer_id;primaryKey"`
	Name          string     `gorm:"column:name"`
	Slug          string     `gorm:"column:slug"`
	LastGUID      *string    `gorm:"column:last_guid"`
	LastPubDate   *time.Time `gorm:"column:last_pub_date"`
	LastSyncedAt  *time.Time `gorm:"column:last_synced_at"`
	LastError     *string    `gorm:"column:last_error"`
	LastItemCount int        `gorm:"column:last_item_count"`
	TotalImported int        `gorm:"column:total_imported"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
}

func (indexerStateRow) TableName() string {
	return "prowlarr_indexer_state"
}

type gormStore struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) Store {
	return &gormStore{db: db}
}

func (s *gormStore) List(ctx context.Context) ([]IndexerState, error) {
	var rows []indexerStateRow
	if err := s.db.WithContext(ctx).Order("indexer_id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]IndexerState, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowToState(r))
	}

	return out, nil
}

func (s *gormStore) Get(ctx context.Context, indexerID int) (IndexerState, error) {
	var row indexerStateRow
	if err := s.db.WithContext(ctx).Where("indexer_id = ?", indexerID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return IndexerState{}, ErrIndexerStateNotFound
		}

		return IndexerState{}, err
	}

	return rowToState(row), nil
}

func (s *gormStore) Upsert(ctx context.Context, state IndexerState) error {
	row := stateToRow(state)

	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "indexer_id"}},
		UpdateAll: true,
	}).Create(&row).Error
}

func rowToState(r indexerStateRow) IndexerState {
	return IndexerState(r)
}

func stateToRow(s IndexerState) indexerStateRow {
	return indexerStateRow(s)
}

// MemoryStore is an in-memory Store for unit tests.
type MemoryStore struct {
	mu     sync.RWMutex
	states map[int]IndexerState
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		states: make(map[int]IndexerState),
	}
}

func cloneState(s IndexerState) IndexerState {
	out := s

	if s.LastGUID != nil {
		v := *s.LastGUID
		out.LastGUID = &v
	}

	if s.LastPubDate != nil {
		t := *s.LastPubDate
		out.LastPubDate = &t
	}

	if s.LastSyncedAt != nil {
		t := *s.LastSyncedAt
		out.LastSyncedAt = &t
	}

	if s.LastError != nil {
		e := *s.LastError
		out.LastError = &e
	}

	return out
}

func (m *MemoryStore) List(_ context.Context) ([]IndexerState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ids := make([]int, 0, len(m.states))
	for id := range m.states {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	out := make([]IndexerState, 0, len(ids))
	for _, id := range ids {
		out = append(out, cloneState(m.states[id]))
	}

	return out, nil
}

func (m *MemoryStore) Get(_ context.Context, indexerID int) (IndexerState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	st, ok := m.states[indexerID]
	if !ok {
		return IndexerState{}, ErrIndexerStateNotFound
	}

	return cloneState(st), nil
}

func (m *MemoryStore) Upsert(_ context.Context, state IndexerState) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.states[state.IndexerID] = cloneState(state)

	return nil
}
