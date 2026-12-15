package savedsearch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type SavedSearch struct {
	ID          string
	Name        string
	Slug        string
	QueryParams Params
	FeedEnabled bool
	FeedLimit   uint
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type CreateInput struct {
	Name        string
	Slug        string
	QueryParams Params
	FeedEnabled bool
	FeedLimit   *uint
}

type UpdateInput struct {
	ID          string
	Name        *string
	Slug        *string
	QueryParams *Params
	FeedEnabled *bool
	FeedLimit   *uint
}

type Service interface {
	List(ctx context.Context) ([]SavedSearch, error)
	GetByID(ctx context.Context, id string) (SavedSearch, error)
	GetBySlug(ctx context.Context, slug string) (SavedSearch, error)
	Create(ctx context.Context, input CreateInput) (SavedSearch, error)
	Update(ctx context.Context, input UpdateInput) (SavedSearch, error)
	Delete(ctx context.Context, id string) error
	ExecuteFeed(
		ctx context.Context,
		slug string,
		limitOverride *uint,
	) (SavedSearch, search.TorrentContentResult, error)
}

type service struct {
	dao    *dao.Query
	search search.TorrentContentSearch
	now    func() time.Time
}

func NewService(q *dao.Query, s search.TorrentContentSearch) Service {
	return &service{
		dao:    q,
		search: s,
		now:    time.Now,
	}
}

func (s *service) List(ctx context.Context) ([]SavedSearch, error) {
	rows, err := s.dao.SavedSearch.WithContext(ctx).
		Order(s.dao.SavedSearch.CreatedAt.Desc(), s.dao.SavedSearch.Name.Asc()).
		Find()
	if err != nil {
		return nil, err
	}

	items := make([]SavedSearch, 0, len(rows))

	for _, row := range rows {
		item, convErr := fromModel(*row)
		if convErr != nil {
			return nil, convErr
		}

		items = append(items, item)
	}

	return items, nil
}

func (s *service) GetByID(ctx context.Context, id string) (SavedSearch, error) {
	row, err := s.dao.SavedSearch.WithContext(ctx).
		Where(s.dao.SavedSearch.ID.Eq(id)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return SavedSearch{}, ErrNotFound
		}

		return SavedSearch{}, err
	}

	return fromModel(*row)
}

func (s *service) GetBySlug(ctx context.Context, slug string) (SavedSearch, error) {
	row, err := s.dao.SavedSearch.WithContext(ctx).
		Where(s.dao.SavedSearch.Slug.Eq(slug)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return SavedSearch{}, ErrNotFound
		}

		return SavedSearch{}, err
	}

	return fromModel(*row)
}

func (s *service) Create(ctx context.Context, input CreateInput) (SavedSearch, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return SavedSearch{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}

	if len(name) > maxNameLength {
		return SavedSearch{}, fmt.Errorf(
			"%w: name must be at most %d characters",
			ErrInvalidInput,
			maxNameLength,
		)
	}

	slug := strings.TrimSpace(input.Slug)
	if slug == "" {
		slug = NormalizeSlug(name)
	}

	if err := ValidateSlug(slug); err != nil {
		return SavedSearch{}, err
	}

	feedLimit := DefaultFeedLimit
	if input.FeedLimit != nil {
		feedLimit = *input.FeedLimit
	}

	if feedLimit == 0 || feedLimit > MaxFeedLimit {
		return SavedSearch{}, fmt.Errorf(
			"%w: feed limit must be between 1 and %d",
			ErrInvalidInput,
			MaxFeedLimit,
		)
	}

	encodedParams, err := EncodeParams(input.QueryParams)
	if err != nil {
		return SavedSearch{}, err
	}

	now := s.now().UTC()
	record := model.SavedSearch{
		Name:        name,
		Slug:        slug,
		QueryParams: encodedParams,
		FeedEnabled: input.FeedEnabled,
		FeedLimit:   feedLimit,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if createErr := s.dao.SavedSearch.WithContext(ctx).Create(&record); createErr != nil {
		if isUniqueViolation(createErr) {
			return SavedSearch{}, ErrSlugTaken
		}

		return SavedSearch{}, createErr
	}

	return fromModel(record)
}

func (s *service) Update(ctx context.Context, input UpdateInput) (SavedSearch, error) {
	if strings.TrimSpace(input.ID) == "" {
		return SavedSearch{}, fmt.Errorf("%w: id is required", ErrInvalidInput)
	}

	existing, err := s.dao.SavedSearch.WithContext(ctx).
		Where(s.dao.SavedSearch.ID.Eq(input.ID)).
		First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return SavedSearch{}, ErrNotFound
		}

		return SavedSearch{}, err
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return SavedSearch{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
		}

		if len(name) > maxNameLength {
			return SavedSearch{}, fmt.Errorf(
				"%w: name must be at most %d characters",
				ErrInvalidInput,
				maxNameLength,
			)
		}

		existing.Name = name
	}

	if input.Slug != nil {
		slug := strings.TrimSpace(*input.Slug)
		if err := ValidateSlug(slug); err != nil {
			return SavedSearch{}, err
		}

		existing.Slug = slug
	}

	if input.QueryParams != nil {
		encoded, encErr := EncodeParams(*input.QueryParams)
		if encErr != nil {
			return SavedSearch{}, encErr
		}

		existing.QueryParams = encoded
	}

	if input.FeedEnabled != nil {
		existing.FeedEnabled = *input.FeedEnabled
	}

	if input.FeedLimit != nil {
		if *input.FeedLimit == 0 || *input.FeedLimit > MaxFeedLimit {
			return SavedSearch{}, fmt.Errorf(
				"%w: feed limit must be between 1 and %d",
				ErrInvalidInput,
				MaxFeedLimit,
			)
		}

		existing.FeedLimit = *input.FeedLimit
	}

	existing.UpdatedAt = s.now().UTC()

	if _, updateErr := s.dao.SavedSearch.WithContext(ctx).
		Where(s.dao.SavedSearch.ID.Eq(existing.ID)).
		UpdateColumns(map[string]any{
			"name":         existing.Name,
			"slug":         existing.Slug,
			"query_params": existing.QueryParams,
			"feed_enabled": existing.FeedEnabled,
			"feed_limit":   existing.FeedLimit,
			"updated_at":   existing.UpdatedAt,
		}); updateErr != nil {
		if isUniqueViolation(updateErr) {
			return SavedSearch{}, ErrSlugTaken
		}

		return SavedSearch{}, updateErr
	}

	return fromModel(*existing)
}

func (s *service) Delete(ctx context.Context, id string) error {
	info, err := s.dao.SavedSearch.WithContext(ctx).
		Where(s.dao.SavedSearch.ID.Eq(id)).
		Delete()
	if err != nil {
		return err
	}

	if info.RowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *service) ExecuteFeed(
	ctx context.Context,
	slug string,
	limitOverride *uint,
) (SavedSearch, search.TorrentContentResult, error) {
	saved, err := s.GetBySlug(ctx, slug)
	if err != nil {
		return SavedSearch{}, search.TorrentContentResult{}, err
	}

	if !saved.FeedEnabled {
		return SavedSearch{}, search.TorrentContentResult{}, ErrNotFound
	}

	limit := saved.FeedLimit
	if limitOverride != nil && *limitOverride > 0 {
		limit = min(*limitOverride, MaxFeedLimit)
	}

	options, optErr := BuildSearchOptions(saved.QueryParams, limit, s.now().UTC())
	if optErr != nil {
		return SavedSearch{}, search.TorrentContentResult{}, optErr
	}

	result, searchErr := s.search.TorrentContent(ctx, options...)
	if searchErr != nil {
		return SavedSearch{}, search.TorrentContentResult{}, searchErr
	}

	return saved, result, nil
}

func fromModel(row model.SavedSearch) (SavedSearch, error) {
	params, err := ParseParams(row.QueryParams)
	if err != nil {
		return SavedSearch{}, err
	}

	return SavedSearch{
		ID:          row.ID,
		Name:        row.Name,
		Slug:        row.Slug,
		QueryParams: params,
		FeedEnabled: row.FeedEnabled,
		FeedLimit:   row.FeedLimit,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}

	return strings.Contains(err.Error(), "duplicate key value")
}
