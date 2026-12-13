package rss

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"gorm.io/gorm"
)

var ErrFeedNotFound = errors.New("RSS feed not found")

// Feed represents a persisted RSS feed subscription.
type Feed struct {
	ID                  string
	Name                string
	URL                 string
	SourceKey           string
	Enabled             bool
	PollIntervalSeconds int
	FetchMetadata       bool
	DefaultContentType  *string
	DefaultTags         []string
	Headers             map[string]string
	LastPolledAt        *time.Time
	LastError           *string
	LastItemCount       int
	TotalImported       int
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// HeaderKeys returns sorted custom header names without exposing secret values.
func (f Feed) HeaderKeys() []string {
	if len(f.Headers) == 0 {
		return []string{}
	}

	keys := make([]string, 0, len(f.Headers))
	for k := range f.Headers {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// IsDue reports whether the feed is enabled and due for polling at now.
func (f Feed) IsDue(now time.Time) bool {
	if !f.Enabled {
		return false
	}

	if f.LastPolledAt == nil {
		return true
	}

	interval := time.Duration(f.PollIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = time.Duration(defaultPollIntervalSecs) * time.Second
	}

	return !now.Before(f.LastPolledAt.Add(interval))
}

// PollResult summarizes a single feed poll attempt.
type PollResult struct {
	Feed            Feed
	ItemsFound      int
	Imported        int
	Failed          int
	MetadataPending int
	Err             error
}

// Store persists RSS feed configurations and poll telemetry.
type Store interface {
	List(ctx context.Context) ([]Feed, error)
	Get(ctx context.Context, id string) (Feed, error)
	Create(ctx context.Context, feed Feed) (Feed, error)
	Update(ctx context.Context, feed Feed) (Feed, error)
	Delete(ctx context.Context, id string) error
	RecordPollResult(
		ctx context.Context,
		id string,
		polledAt time.Time,
		itemsFound int,
		imported int,
		lastErr *string,
	) (Feed, error)
}

type rssFeedRow struct {
	ID                  string     `gorm:"column:id;primaryKey"`
	Name                string     `gorm:"column:name"`
	URL                 string     `gorm:"column:url"`
	SourceKey           string     `gorm:"column:source_key"`
	Enabled             bool       `gorm:"column:enabled"`
	PollIntervalSeconds int        `gorm:"column:poll_interval_seconds"`
	FetchMetadata       bool       `gorm:"column:fetch_metadata"`
	DefaultContentType  *string    `gorm:"column:default_content_type"`
	DefaultTags         []byte     `gorm:"column:default_tags;type:jsonb"`
	Headers             []byte     `gorm:"column:headers;type:jsonb"`
	LastPolledAt        *time.Time `gorm:"column:last_polled_at"`
	LastError           *string    `gorm:"column:last_error"`
	LastItemCount       int        `gorm:"column:last_item_count"`
	TotalImported       int        `gorm:"column:total_imported"`
	CreatedAt           time.Time  `gorm:"column:created_at"`
	UpdatedAt           time.Time  `gorm:"column:updated_at"`
}

func (rssFeedRow) TableName() string {
	return "rss_feeds"
}

type gormStore struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) Store {
	return &gormStore{db: db}
}

func (s *gormStore) List(ctx context.Context) ([]Feed, error) {
	var rows []rssFeedRow
	if err := s.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]Feed, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowToFeed(r))
	}

	return out, nil
}

func (s *gormStore) Get(ctx context.Context, id string) (Feed, error) {
	var row rssFeedRow
	if err := s.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Feed{}, ErrFeedNotFound
		}

		return Feed{}, err
	}

	return rowToFeed(row), nil
}

func (s *gormStore) Create(ctx context.Context, feed Feed) (Feed, error) {
	row := feedToRow(feed)
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return Feed{}, err
	}

	return rowToFeed(row), nil
}

func (s *gormStore) Update(ctx context.Context, feed Feed) (Feed, error) {
	row := feedToRow(feed)
	updates := map[string]any{
		"name":                  row.Name,
		"url":                   row.URL,
		"source_key":            row.SourceKey,
		"enabled":               row.Enabled,
		"poll_interval_seconds": row.PollIntervalSeconds,
		"fetch_metadata":        row.FetchMetadata,
		"default_content_type":  row.DefaultContentType,
		"default_tags":          row.DefaultTags,
		"headers":               row.Headers,
		"updated_at":            row.UpdatedAt,
	}

	res := s.db.WithContext(ctx).Model(&rssFeedRow{}).Where("id = ?", feed.ID).Updates(updates)
	if res.Error != nil {
		return Feed{}, res.Error
	}

	if res.RowsAffected == 0 {
		return Feed{}, ErrFeedNotFound
	}

	return s.Get(ctx, feed.ID)
}

func (s *gormStore) Delete(ctx context.Context, id string) error {
	res := s.db.WithContext(ctx).Where("id = ?", id).Delete(&rssFeedRow{})
	if res.Error != nil {
		return res.Error
	}

	if res.RowsAffected == 0 {
		return ErrFeedNotFound
	}

	return nil
}

func (s *gormStore) RecordPollResult(
	ctx context.Context,
	id string,
	polledAt time.Time,
	itemsFound int,
	imported int,
	lastErr *string,
) (Feed, error) {
	updates := map[string]any{
		"last_polled_at":  polledAt,
		"last_error":      lastErr,
		"last_item_count": itemsFound,
		"total_imported":  gorm.Expr("total_imported + ?", imported),
		"updated_at":      polledAt,
	}

	res := s.db.WithContext(ctx).Model(&rssFeedRow{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return Feed{}, res.Error
	}

	if res.RowsAffected == 0 {
		return Feed{}, ErrFeedNotFound
	}

	return s.Get(ctx, id)
}

func feedToRow(f Feed) rssFeedRow {
	tagsJSON := []byte("[]")

	if len(f.DefaultTags) > 0 {
		if b, err := json.Marshal(f.DefaultTags); err == nil {
			tagsJSON = b
		}
	}

	headersJSON := []byte("{}")

	if len(f.Headers) > 0 {
		if b, err := json.Marshal(f.Headers); err == nil {
			headersJSON = b
		}
	}

	return rssFeedRow{
		ID:                  f.ID,
		Name:                f.Name,
		URL:                 f.URL,
		SourceKey:           f.SourceKey,
		Enabled:             f.Enabled,
		PollIntervalSeconds: f.PollIntervalSeconds,
		FetchMetadata:       f.FetchMetadata,
		DefaultContentType:  f.DefaultContentType,
		DefaultTags:         tagsJSON,
		Headers:             headersJSON,
		LastPolledAt:        f.LastPolledAt,
		LastError:           f.LastError,
		LastItemCount:       f.LastItemCount,
		TotalImported:       f.TotalImported,
		CreatedAt:           f.CreatedAt,
		UpdatedAt:           f.UpdatedAt,
	}
}

func rowToFeed(r rssFeedRow) Feed {
	var tags []string
	if len(r.DefaultTags) > 0 {
		_ = json.Unmarshal(r.DefaultTags, &tags)
	}

	if tags == nil {
		tags = []string{}
	}

	var headers map[string]string
	if len(r.Headers) > 0 {
		_ = json.Unmarshal(r.Headers, &headers)
	}

	if headers == nil {
		headers = map[string]string{}
	}

	return Feed{
		ID:                  r.ID,
		Name:                r.Name,
		URL:                 r.URL,
		SourceKey:           r.SourceKey,
		Enabled:             r.Enabled,
		PollIntervalSeconds: r.PollIntervalSeconds,
		FetchMetadata:       r.FetchMetadata,
		DefaultContentType:  r.DefaultContentType,
		DefaultTags:         tags,
		Headers:             headers,
		LastPolledAt:        r.LastPolledAt,
		LastError:           r.LastError,
		LastItemCount:       r.LastItemCount,
		TotalImported:       r.TotalImported,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
	}
}

// MemoryStore is a thread-safe in-memory Store for unit tests.
type MemoryStore struct {
	mu    sync.RWMutex
	feeds map[string]Feed
	order []string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		feeds: make(map[string]Feed),
	}
}

func cloneFeed(f Feed) Feed {
	out := f

	if f.DefaultContentType != nil {
		v := *f.DefaultContentType
		out.DefaultContentType = &v
	}

	out.DefaultTags = slices.Clone(f.DefaultTags)
	if out.DefaultTags == nil {
		out.DefaultTags = []string{}
	}

	out.Headers = maps.Clone(f.Headers)
	if out.Headers == nil {
		out.Headers = map[string]string{}
	}

	if f.LastPolledAt != nil {
		t := *f.LastPolledAt
		out.LastPolledAt = &t
	}

	if f.LastError != nil {
		e := *f.LastError
		out.LastError = &e
	}

	return out
}

func (m *MemoryStore) List(_ context.Context) ([]Feed, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]Feed, 0, len(m.order))

	for _, id := range m.order {
		if f, ok := m.feeds[id]; ok {
			out = append(out, cloneFeed(f))
		}
	}

	return out, nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (Feed, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	f, ok := m.feeds[id]
	if !ok {
		return Feed{}, ErrFeedNotFound
	}

	return cloneFeed(f), nil
}

func (m *MemoryStore) Create(_ context.Context, feed Feed) (Feed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cloned := cloneFeed(feed)
	m.feeds[cloned.ID] = cloned
	m.order = append(m.order, cloned.ID)

	return cloneFeed(cloned), nil
}

func (m *MemoryStore) Update(_ context.Context, feed Feed) (Feed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.feeds[feed.ID]
	if !ok {
		return Feed{}, ErrFeedNotFound
	}

	updated := cloneFeed(feed)
	updated.LastPolledAt = existing.LastPolledAt
	updated.LastError = existing.LastError
	updated.LastItemCount = existing.LastItemCount
	updated.TotalImported = existing.TotalImported
	updated.CreatedAt = existing.CreatedAt
	m.feeds[feed.ID] = updated

	return cloneFeed(updated), nil
}

func (m *MemoryStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.feeds[id]; !ok {
		return ErrFeedNotFound
	}

	delete(m.feeds, id)

	m.order = slices.DeleteFunc(m.order, func(existing string) bool {
		return existing == id
	})

	return nil
}

func (m *MemoryStore) RecordPollResult(
	_ context.Context,
	id string,
	polledAt time.Time,
	itemsFound int,
	imported int,
	lastErr *string,
) (Feed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.feeds[id]
	if !ok {
		return Feed{}, ErrFeedNotFound
	}

	t := polledAt
	existing.LastPolledAt = &t

	if lastErr != nil {
		e := *lastErr
		existing.LastError = &e
	} else {
		existing.LastError = nil
	}

	existing.LastItemCount = itemsFound
	existing.TotalImported += imported
	existing.UpdatedAt = polledAt
	m.feeds[id] = existing

	return cloneFeed(existing), nil
}
