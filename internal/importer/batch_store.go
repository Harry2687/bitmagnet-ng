package importer

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"gorm.io/gorm"
)

const (
	BatchStatusRunning   = "running"
	BatchStatusCompleted = "completed"
	BatchStatusFailed    = "failed"
	maxStoredBatchErrors = 50
)

var ErrBatchNotFound = errors.New("import batch not found")

type BatchRecord struct {
	ID              string     `json:"importId"`
	Status          string     `json:"status"`
	TotalItems      int        `json:"totalItems"`
	ImportedItems   int        `json:"importedItems"`
	FailedItems     int        `json:"failedItems"`
	MetadataPending int        `json:"metadataPending"`
	Errors          []string   `json:"errors"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	CompletedAt     *time.Time `json:"completedAt,omitempty"`
}

type BatchStore interface {
	Create(ctx context.Context, record BatchRecord) error
	Update(ctx context.Context, record BatchRecord) error
	Get(ctx context.Context, id string) (BatchRecord, error)
}

type gormBatchStore struct {
	db *gorm.DB
}

func NewBatchStore(db *gorm.DB) BatchStore {
	return &gormBatchStore{db: db}
}

type importBatchRow struct {
	ID              string     `gorm:"column:id;primaryKey"`
	Status          string     `gorm:"column:status"`
	TotalItems      int        `gorm:"column:total_items"`
	ImportedItems   int        `gorm:"column:imported_items"`
	FailedItems     int        `gorm:"column:failed_items"`
	MetadataPending int        `gorm:"column:metadata_pending"`
	Errors          []byte     `gorm:"column:errors;type:jsonb"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
	CompletedAt     *time.Time `gorm:"column:completed_at"`
}

func (importBatchRow) TableName() string {
	return "import_batches"
}

func marshalBatchErrors(errs []string) []byte {
	if len(errs) == 0 {
		return []byte("[]")
	}

	if len(errs) > maxStoredBatchErrors {
		errs = errs[:maxStoredBatchErrors]
	}

	b, err := json.Marshal(errs)
	if err != nil {
		return []byte("[]")
	}

	return b
}

func (s *gormBatchStore) Create(ctx context.Context, record BatchRecord) error {
	now := time.Now().UTC()
	if record.CreatedAt.IsZero() {
		record.CreatedAt = now
	}

	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = now
	}

	row := importBatchRow{
		ID:              record.ID,
		Status:          record.Status,
		TotalItems:      record.TotalItems,
		ImportedItems:   record.ImportedItems,
		FailedItems:     record.FailedItems,
		MetadataPending: record.MetadataPending,
		Errors:          marshalBatchErrors(record.Errors),
		CreatedAt:       record.CreatedAt,
		UpdatedAt:       record.UpdatedAt,
		CompletedAt:     record.CompletedAt,
	}

	return s.db.WithContext(ctx).Create(&row).Error
}

func (s *gormBatchStore) Update(ctx context.Context, record BatchRecord) error {
	now := time.Now().UTC()
	updates := map[string]any{
		"status":           record.Status,
		"total_items":      record.TotalItems,
		"imported_items":   record.ImportedItems,
		"failed_items":     record.FailedItems,
		"metadata_pending": record.MetadataPending,
		"errors":           marshalBatchErrors(record.Errors),
		"updated_at":       now,
		"completed_at":     record.CompletedAt,
	}

	return s.db.WithContext(ctx).
		Model(&importBatchRow{}).
		Where("id = ?", record.ID).
		Updates(updates).Error
}

func (s *gormBatchStore) Get(ctx context.Context, id string) (BatchRecord, error) {
	var row importBatchRow

	err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return BatchRecord{}, ErrBatchNotFound
		}

		return BatchRecord{}, err
	}

	var errs []string
	if len(row.Errors) > 0 {
		_ = json.Unmarshal(row.Errors, &errs)
	}

	if errs == nil {
		errs = []string{}
	}

	return BatchRecord{
		ID:              row.ID,
		Status:          row.Status,
		TotalItems:      row.TotalItems,
		ImportedItems:   row.ImportedItems,
		FailedItems:     row.FailedItems,
		MetadataPending: row.MetadataPending,
		Errors:          errs,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		CompletedAt:     row.CompletedAt,
	}, nil
}

// MemoryBatchStore is a thread-safe in-memory BatchStore for tests.
type MemoryBatchStore struct {
	mu      sync.RWMutex
	records map[string]BatchRecord
}

func NewMemoryBatchStore() *MemoryBatchStore {
	return &MemoryBatchStore{
		records: make(map[string]BatchRecord),
	}
}

func (m *MemoryBatchStore) Create(_ context.Context, record BatchRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if record.Errors == nil {
		record.Errors = []string{}
	}

	m.records[record.ID] = record

	return nil
}

func (m *MemoryBatchStore) Update(_ context.Context, record BatchRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if record.Errors == nil {
		record.Errors = []string{}
	}

	m.records[record.ID] = record

	return nil
}

func (m *MemoryBatchStore) Get(_ context.Context, id string) (BatchRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	rec, ok := m.records[id]
	if !ok {
		return BatchRecord{}, ErrBatchNotFound
	}

	return rec, nil
}
