package rss

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"go.uber.org/zap"
)

const (
	maxSampleTitles   = 5
	maxFeedNameLength = 120
	maxSourceKeyLen   = 64
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

// CreateInput holds parameters to register a new RSS feed.
type CreateInput struct {
	Name                string
	URL                 string
	SourceKey           string
	Enabled             *bool
	PollIntervalSeconds *int
	FetchMetadata       *bool
	DefaultContentType  *string
	DefaultTags         []string
	Headers             map[string]string
}

// UpdateInput holds partial updates for an existing RSS feed.
type UpdateInput struct {
	ID                  string
	Name                *string
	URL                 *string
	SourceKey           *string
	Enabled             *bool
	PollIntervalSeconds *int
	FetchMetadata       *bool
	DefaultContentType  *string
	ClearContentType    bool
	DefaultTags         *[]string
	Headers             map[string]string
	HasHeaders          bool
	ClearHeaders        bool
}

// TestResult reports the outcome of testing a candidate RSS feed URL.
type TestResult struct {
	OK           bool
	ItemsFound   int
	SampleTitles []string
	Error        string
}

// Service manages RSS feed configurations and polling execution.
type Service interface {
	List(ctx context.Context) ([]Feed, error)
	Get(ctx context.Context, id string) (Feed, error)
	Create(ctx context.Context, input CreateInput) (Feed, error)
	Update(ctx context.Context, input UpdateInput) (Feed, error)
	Delete(ctx context.Context, id string) error
	PollNow(ctx context.Context, id string) (PollResult, error)
	PollDue(ctx context.Context) error
	TestURL(ctx context.Context, rawURL string, headers map[string]string) TestResult
}

type service struct {
	cfg        Config
	store      Store
	importer   importer.Importer
	httpClient *http.Client
	logger     *zap.SugaredLogger
	now        func() time.Time
}

func NewService(
	cfg Config,
	store Store,
	imp importer.Importer,
	httpClient *http.Client,
	logger *zap.SugaredLogger,
) Service {
	normCfg := cfg.normalized()
	if httpClient == nil {
		httpClient = NewHTTPClient(normCfg)
	}

	if logger == nil {
		logger = zap.NewNop().Sugar()
	}

	return &service{
		cfg:        normCfg,
		store:      store,
		importer:   imp,
		httpClient: httpClient,
		logger:     logger,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *service) List(ctx context.Context) ([]Feed, error) {
	return s.store.List(ctx)
}

func (s *service) Get(ctx context.Context, id string) (Feed, error) {
	return s.store.Get(ctx, strings.TrimSpace(id))
}

func (s *service) Create(ctx context.Context, input CreateInput) (Feed, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Feed{}, errors.New("feed name is required")
	}

	if len(name) > maxFeedNameLength {
		return Feed{}, fmt.Errorf("feed name must be at most %d characters", maxFeedNameLength)
	}

	parsedURL, err := ValidateHTTPURL(input.URL, s.cfg.AllowPrivate)
	if err != nil {
		return Feed{}, err
	}

	sourceKey, err := normalizeSourceKey(input.SourceKey, name)
	if err != nil {
		return Feed{}, err
	}

	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	pollInterval := defaultPollIntervalSecs
	if input.PollIntervalSeconds != nil {
		pollInterval = *input.PollIntervalSeconds
	}

	if err := validatePollInterval(pollInterval); err != nil {
		return Feed{}, err
	}

	fetchMetadata := true
	if input.FetchMetadata != nil {
		fetchMetadata = *input.FetchMetadata
	}

	contentType, hasContentType, err := normalizeContentType(input.DefaultContentType)
	if err != nil {
		return Feed{}, err
	}

	var defaultContentType *string
	if hasContentType {
		defaultContentType = &contentType
	}

	tags, err := normalizeTags(input.DefaultTags)
	if err != nil {
		return Feed{}, err
	}

	headers := normalizeHeaders(input.Headers)
	now := s.now()

	feed := Feed{
		ID:                  newFeedID(),
		Name:                name,
		URL:                 parsedURL.String(),
		SourceKey:           sourceKey,
		Enabled:             enabled,
		PollIntervalSeconds: pollInterval,
		FetchMetadata:       fetchMetadata,
		DefaultContentType:  defaultContentType,
		DefaultTags:         tags,
		Headers:             headers,
		CreatedAt:           now,
		UpdatedAt:           now,
	}

	return s.store.Create(ctx, feed)
}

func (s *service) Update(ctx context.Context, input UpdateInput) (Feed, error) {
	existing, err := s.store.Get(ctx, strings.TrimSpace(input.ID))
	if err != nil {
		return Feed{}, err
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return Feed{}, errors.New("feed name is required")
		}

		if len(name) > maxFeedNameLength {
			return Feed{}, fmt.Errorf("feed name must be at most %d characters", maxFeedNameLength)
		}

		existing.Name = name
	}

	if input.URL != nil {
		parsedURL, urlErr := ValidateHTTPURL(*input.URL, s.cfg.AllowPrivate)
		if urlErr != nil {
			return Feed{}, urlErr
		}

		existing.URL = parsedURL.String()
	}

	if input.SourceKey != nil {
		sourceKey, keyErr := normalizeSourceKey(*input.SourceKey, existing.Name)
		if keyErr != nil {
			return Feed{}, keyErr
		}

		existing.SourceKey = sourceKey
	}

	if input.Enabled != nil {
		existing.Enabled = *input.Enabled
	}

	if input.PollIntervalSeconds != nil {
		if ivErr := validatePollInterval(*input.PollIntervalSeconds); ivErr != nil {
			return Feed{}, ivErr
		}

		existing.PollIntervalSeconds = *input.PollIntervalSeconds
	}

	if input.FetchMetadata != nil {
		existing.FetchMetadata = *input.FetchMetadata
	}

	switch {
	case input.ClearContentType:
		existing.DefaultContentType = nil
	case input.DefaultContentType != nil:
		ct, hasCT, ctErr := normalizeContentType(input.DefaultContentType)
		if ctErr != nil {
			return Feed{}, ctErr
		}

		if hasCT {
			existing.DefaultContentType = &ct
		} else {
			existing.DefaultContentType = nil
		}
	}

	if input.DefaultTags != nil {
		tags, tagErr := normalizeTags(*input.DefaultTags)
		if tagErr != nil {
			return Feed{}, tagErr
		}

		existing.DefaultTags = tags
	}

	switch {
	case input.ClearHeaders:
		existing.Headers = map[string]string{}
	case input.HasHeaders:
		existing.Headers = normalizeHeaders(input.Headers)
	}

	existing.UpdatedAt = s.now()

	return s.store.Update(ctx, existing)
}

func (s *service) Delete(ctx context.Context, id string) error {
	return s.store.Delete(ctx, strings.TrimSpace(id))
}

func (s *service) TestURL(ctx context.Context, rawURL string, headers map[string]string) TestResult {
	body, err := fetchBoundedBytes(
		ctx,
		s.httpClient,
		rawURL,
		normalizeHeaders(headers),
		s.cfg.MaxFeedBytes,
		s.cfg.AllowPrivate,
	)
	if err != nil {
		return TestResult{
			OK:           false,
			SampleTitles: []string{},
			Error:        err.Error(),
		}
	}

	entries, err := ParseFeed(body)
	if err != nil {
		return TestResult{
			OK:           false,
			SampleTitles: []string{},
			Error:        err.Error(),
		}
	}

	sampleCount := min(len(entries), maxSampleTitles)
	titles := make([]string, 0, sampleCount)

	for _, entry := range entries[:sampleCount] {
		title := entry.Title
		if title == "" && entry.InfoHash != (protocol.ID{}) {
			title = entry.InfoHash.String()
		}

		titles = append(titles, title)
	}

	return TestResult{
		OK:           true,
		ItemsFound:   len(entries),
		SampleTitles: titles,
	}
}

func (s *service) PollNow(ctx context.Context, id string) (PollResult, error) {
	feed, err := s.store.Get(ctx, strings.TrimSpace(id))
	if err != nil {
		return PollResult{}, err
	}

	return s.pollFeed(ctx, feed), nil
}

func (s *service) PollDue(ctx context.Context) error {
	feeds, err := s.store.List(ctx)
	if err != nil {
		return err
	}

	now := s.now()

	for _, feed := range feeds {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if !feed.IsDue(now) {
			continue
		}

		res := s.pollFeed(ctx, feed)
		if res.Err != nil {
			s.logger.Warnw("RSS feed poll failed", "feedId", feed.ID, "name", feed.Name, "error", res.Err)
		} else {
			s.logger.Infow(
				"RSS feed polled",
				"feedId", feed.ID,
				"name", feed.Name,
				"itemsFound", res.ItemsFound,
				"imported", res.Imported,
				"failed", res.Failed,
			)
		}
	}

	return nil
}

func (s *service) pollFeed(ctx context.Context, feed Feed) PollResult {
	polledAt := s.now()

	body, err := fetchBoundedBytes(
		ctx,
		s.httpClient,
		feed.URL,
		feed.Headers,
		s.cfg.MaxFeedBytes,
		s.cfg.AllowPrivate,
	)
	if err != nil {
		return s.recordPollFailure(ctx, feed, polledAt, 0, err)
	}

	entries, err := ParseFeed(body)
	if err != nil {
		return s.recordPollFailure(ctx, feed, polledAt, 0, err)
	}

	items, buildFailed, firstErr := s.entriesToImportItems(ctx, feed, entries)

	if len(items) == 0 {
		var lastErr *string

		if buildFailed > 0 {
			msg := fmt.Sprintf("all %d feed items failed to resolve torrent metadata", buildFailed)
			if firstErr != nil {
				msg = fmt.Sprintf("%s (%s)", msg, firstErr.Error())
			}

			lastErr = &msg
		}

		updated, storeErr := s.store.RecordPollResult(ctx, feed.ID, polledAt, len(entries), 0, lastErr)
		if storeErr == nil {
			feed = updated
		}

		var resErr error
		if lastErr != nil {
			resErr = errors.New(*lastErr)
		}

		return PollResult{
			Feed:       feed,
			ItemsFound: len(entries),
			Failed:     buildFailed,
			Err:        resErr,
		}
	}

	active := s.importer.New(ctx, importer.Info{
		ID: fmt.Sprintf("rss-%s-%d", feed.ID, polledAt.Unix()),
	})

	for _, item := range items {
		if importErr := active.Import(item); importErr != nil {
			_ = active.Close()

			return s.recordPollFailure(ctx, feed, polledAt, len(entries), importErr)
		}
	}

	active.Drain()

	closeErr := active.Close()
	stats := active.Stats()

	var lastErr *string

	if closeErr != nil {
		msg := closeErr.Error()
		lastErr = &msg
	}

	updated, storeErr := s.store.RecordPollResult(
		ctx,
		feed.ID,
		polledAt,
		len(entries),
		stats.ImportedItems,
		lastErr,
	)
	if storeErr == nil {
		feed = updated
	}

	return PollResult{
		Feed:            feed,
		ItemsFound:      len(entries),
		Imported:        stats.ImportedItems,
		Failed:          stats.FailedItems + buildFailed,
		MetadataPending: stats.MetadataPending,
		Err:             closeErr,
	}
}

func (s *service) recordPollFailure(
	ctx context.Context,
	feed Feed,
	polledAt time.Time,
	itemsFound int,
	err error,
) PollResult {
	msg := err.Error()

	updated, storeErr := s.store.RecordPollResult(ctx, feed.ID, polledAt, itemsFound, 0, &msg)
	if storeErr == nil {
		feed = updated
	}

	return PollResult{
		Feed:       feed,
		ItemsFound: itemsFound,
		Err:        err,
	}
}

func (s *service) entriesToImportItems(
	ctx context.Context,
	feed Feed,
	entries []ParsedEntry,
) ([]importer.Item, int, error) {
	items := make([]importer.Item, 0, len(entries))
	failed := 0

	var (
		firstErr           error
		defaultContentType model.NullContentType
	)

	if feed.DefaultContentType != nil {
		if ct, err := model.ParseContentType(*feed.DefaultContentType); err == nil {
			defaultContentType = model.NewNullContentType(ct)
		}
	}

	for _, entry := range entries {
		item, err := s.entryToImportItem(ctx, feed, entry, defaultContentType)
		if err != nil {
			failed++

			if firstErr == nil {
				firstErr = err
				s.logger.Warnw(
					"failed to resolve RSS feed item",
					"feedId", feed.ID,
					"name", feed.Name,
					"title", entry.Title,
					"error", err,
				)
			} else {
				s.logger.Debugw(
					"failed to resolve RSS feed item",
					"feedId", feed.ID,
					"name", feed.Name,
					"title", entry.Title,
					"error", err,
				)
			}

			continue
		}

		items = append(items, item)
	}

	return items, failed, firstErr
}

func (s *service) entryToImportItem(
	ctx context.Context,
	feed Feed,
	entry ParsedEntry,
	defaultContentType model.NullContentType,
) (importer.Item, error) {
	item := importer.Item{
		Source:        feed.SourceKey,
		InfoHash:      entry.InfoHash,
		MagnetURI:     entry.MagnetURI,
		Name:          entry.Title,
		Size:          entry.Size,
		Seeders:       entry.Seeders,
		Leechers:      entry.Leechers,
		PublishedAt:   entry.PublishedAt,
		ContentType:   entry.ContentType,
		ContentSource: entry.ContentSource,
		ContentID:     entry.ContentID,
		FetchMetadata: feed.FetchMetadata,
	}

	if item.InfoHash == (protocol.ID{}) && item.MagnetURI == "" && entry.TorrentURL != "" {
		dlRes, err := fetchTorrentOrMagnet(
			ctx,
			s.httpClient,
			entry.TorrentURL,
			feed.Headers,
			s.cfg.MaxTorrentBytes,
			s.cfg.AllowPrivate,
		)
		if err != nil {
			return importer.Item{}, fmt.Errorf("download enclosure: %w", err)
		}

		if dlRes.MagnetURI != "" {
			item.MagnetURI = dlRes.MagnetURI
		} else {
			meta, parseErr := ParseTorrentBytes(dlRes.TorrentBytes)
			if parseErr != nil {
				return importer.Item{}, fmt.Errorf("parse .torrent enclosure: %w", parseErr)
			}

			item.InfoHash = meta.InfoHash
			if item.Name == "" {
				item.Name = meta.Name
			}

			if meta.Size > 0 {
				item.Size = meta.Size
			}

			item.Private = meta.Private
			item.Files = meta.Files
		}
	}

	if !item.ContentType.Valid && defaultContentType.Valid {
		item.ContentType = defaultContentType
	}

	mergedTags := make([]string, 0, len(feed.DefaultTags)+len(entry.Tags)+1)
	mergedTags = append(mergedTags, "rss")
	mergedTags = append(mergedTags, feed.DefaultTags...)
	mergedTags = append(mergedTags, entry.Tags...)
	item.Tags = mergedTags

	if err := item.NormalizeAndValidate(); err != nil {
		return importer.Item{}, fmt.Errorf("validate item: %w", err)
	}

	return item, nil
}

func normalizeSourceKey(raw, fallbackName string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		slug := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(fallbackName), "-"), "-")
		if slug == "" {
			slug = "feed"
		}

		trimmed = "rss:" + slug
	}

	if len(trimmed) > maxSourceKeyLen {
		trimmed = trimmed[:maxSourceKeyLen]
	}

	return trimmed, nil
}

func validatePollInterval(seconds int) error {
	if seconds < minPollIntervalSecs || seconds > maxPollIntervalSecs {
		return fmt.Errorf(
			"poll interval must be between %d and %d seconds",
			minPollIntervalSecs,
			maxPollIntervalSecs,
		)
	}

	return nil
}

func normalizeContentType(raw *string) (string, bool, error) {
	if raw == nil {
		return "", false, nil
	}

	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return "", false, nil
	}

	ct, err := model.ParseContentType(trimmed)
	if err != nil {
		return "", false, fmt.Errorf("invalid default content type %q: %w", trimmed, err)
	}

	return string(ct), true, nil
}

func normalizeTags(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}

	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))

	for _, tag := range raw {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			continue
		}

		if err := model.ValidateTagName(trimmed); err != nil {
			return nil, fmt.Errorf("invalid default tag %q: %w", trimmed, err)
		}

		if _, dup := seen[trimmed]; dup {
			continue
		}

		seen[trimmed] = struct{}{}

		out = append(out, trimmed)
	}

	return out, nil
}

func normalizeHeaders(raw map[string]string) map[string]string {
	if len(raw) == 0 {
		return map[string]string{}
	}

	out := make(map[string]string, len(raw))

	for k, v := range raw {
		tk := strings.TrimSpace(k)
		if tk == "" {
			continue
		}

		out[tk] = strings.TrimSpace(v)
	}

	return maps.Clone(out)
}

func newFeedID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("rss-%d", time.Now().UnixNano())
	}

	return hex.EncodeToString(b[:])
}
