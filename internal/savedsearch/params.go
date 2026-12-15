package savedsearch

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/fts"
	q "github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
)

const (
	DefaultFeedLimit uint = 50
	MaxFeedLimit     uint = 200
	maxNameLength         = 120
	maxSlugLength         = 80

	searchScopeAll   = "all"
	searchScopeName  = "name"
	searchScopeFiles = "files"
)

var (
	slugRegexp    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	nonSlugRegexp = regexp.MustCompile(`[^a-z0-9]+`)
	isoDateLayout = "2006-01-02"

	publishedPresetDays = map[string]int{
		"24h": 1,
		"7d":  7,
		"30d": 30,
		"90d": 90,
		"1y":  365,
	}
)

type NumericRange struct {
	Min *uint `json:"min,omitempty"`
	Max *uint `json:"max,omitempty"`
}

type PublishedRange struct {
	Preset string `json:"preset,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
}

type OrderBy struct {
	Field      string `json:"field"`
	Descending bool   `json:"descending"`
}

type Facets struct {
	Genre           []string `json:"genre,omitempty"`
	Language        []string `json:"language,omitempty"`
	FileType        []string `json:"fileType,omitempty"`
	TorrentSource   []string `json:"torrentSource,omitempty"`
	TorrentTag      []string `json:"torrentTag,omitempty"`
	VideoResolution []string `json:"videoResolution,omitempty"`
	VideoSource     []string `json:"videoSource,omitempty"`
}

type Params struct {
	QueryString    string          `json:"queryString,omitempty"`
	SearchScope    string          `json:"searchScope,omitempty"`
	PartialMatch   bool            `json:"partialMatch,omitempty"`
	ContentType    *string         `json:"contentType,omitempty"`
	SizeRange      *NumericRange   `json:"sizeRange,omitempty"`
	SeedersRange   *NumericRange   `json:"seedersRange,omitempty"`
	PublishedRange *PublishedRange `json:"publishedRange,omitempty"`
	Facets         Facets          `json:"facets,omitempty"`
	OrderBy        *OrderBy        `json:"orderBy,omitempty"`
}

// NormalizeSlug converts arbitrary text into a lowercase URL-safe hyphenated slug.
func NormalizeSlug(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	slug := strings.Trim(nonSlugRegexp.ReplaceAllString(lower, "-"), "-")

	if len(slug) > maxSlugLength {
		slug = strings.TrimRight(slug[:maxSlugLength], "-")
	}

	return slug
}

func ValidateSlug(slug string) error {
	if slug == "" {
		return fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	if len(slug) > maxSlugLength {
		return fmt.Errorf("%w: slug must be at most %d characters", ErrInvalidInput, maxSlugLength)
	}

	if !slugRegexp.MatchString(slug) {
		return fmt.Errorf(
			"%w: slug may only contain lowercase letters, digits, and single hyphens",
			ErrInvalidInput,
		)
	}

	return nil
}

func ValidateParams(p Params) error {
	switch p.SearchScope {
	case "", searchScopeAll, searchScopeName, searchScopeFiles:
	default:
		return fmt.Errorf("%w: invalid search scope %q", ErrInvalidInput, p.SearchScope)
	}

	if p.PublishedRange != nil {
		if _, _, err := ResolvePublishedAtRange(p.PublishedRange, time.Now().UTC()); err != nil {
			return err
		}
	}

	if p.OrderBy != nil && p.OrderBy.Field != "" {
		if _, err := search.ParseTorrentContentOrderBy(p.OrderBy.Field); err != nil {
			return fmt.Errorf("%w: invalid orderBy field %q", ErrInvalidInput, p.OrderBy.Field)
		}
	}

	return nil
}

func EncodeParams(p Params) (string, error) {
	p.QueryString = strings.TrimSpace(p.QueryString)
	if p.SearchScope == searchScopeAll {
		p.SearchScope = ""
	}

	if err := ValidateParams(p); err != nil {
		return "", err
	}

	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("failed to marshal saved search params: %w", err)
	}

	return string(raw), nil
}

func ParseParams(raw string) (Params, error) {
	if strings.TrimSpace(raw) == "" {
		return Params{}, nil
	}

	var p Params
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Params{}, fmt.Errorf("failed to unmarshal saved search params: %w", err)
	}

	return p, nil
}

func ResolvePublishedAtRange(r *PublishedRange, now time.Time) (from, to *time.Time, err error) {
	if r == nil {
		return nil, nil, nil
	}

	if r.Preset != "" {
		days, ok := publishedPresetDays[r.Preset]
		if !ok {
			return nil, nil, fmt.Errorf("%w: invalid published preset %q", ErrInvalidInput, r.Preset)
		}

		t := now.UTC().Add(-time.Duration(days) * 24 * time.Hour)

		return &t, nil, nil
	}

	if r.From != "" {
		parsed, parseErr := time.Parse(isoDateLayout, r.From)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%w: invalid published from date %q", ErrInvalidInput, r.From)
		}

		t := parsed.UTC()
		from = &t
	}

	if r.To != "" {
		parsed, parseErr := time.Parse(isoDateLayout, r.To)
		if parseErr != nil {
			return nil, nil, fmt.Errorf("%w: invalid published to date %q", ErrInvalidInput, r.To)
		}

		t := parsed.UTC().Add(24*time.Hour - time.Millisecond)
		to = &t
	}

	return from, to, nil
}

func BuildSearchOptions(p Params, limit uint, now time.Time) ([]q.Option, error) {
	if err := ValidateParams(p); err != nil {
		return nil, err
	}

	if limit == 0 {
		limit = DefaultFeedLimit
	}

	if limit > MaxFeedLimit {
		limit = MaxFeedLimit
	}

	options := []q.Option{
		q.DefaultOption(),
		q.Cached(),
		search.TorrentContentCoreJoins(),
		search.HydrateTorrentContentContent(),
		search.HydrateTorrentContentTorrent(),
		q.Limit(limit),
		q.Offset(0),
	}

	queryStr := strings.TrimSpace(p.QueryString)
	hasQuery := queryStr != ""

	if hasQuery {
		defaultWeight := searchScopeWeight(p.SearchScope)

		options = append(options, q.SearchStringWithOptions(
			queryStr,
			fts.QueryOptions{
				DefaultWeight: defaultWeight,
				PrefixMatch:   p.PartialMatch,
			},
		))

		if p.SearchScope == searchScopeFiles {
			fileTerms := fts.ExtractFileMatchTerms(queryStr, defaultWeight)
			if len(fileTerms) > 0 {
				options = append(options, q.Where(search.TorrentContentFilesMatchCriteria(fileTerms)))
			}
		}
	}

	qFacets := buildFacets(p)
	if len(qFacets) > 0 {
		options = append(options, q.WithFacet(qFacets...))
	}

	if p.SizeRange != nil && (p.SizeRange.Min != nil || p.SizeRange.Max != nil) {
		options = append(
			options,
			q.Where(search.TorrentContentSizeRangeCriteria(p.SizeRange.Min, p.SizeRange.Max)),
		)
	}

	if p.SeedersRange != nil && (p.SeedersRange.Min != nil || p.SeedersRange.Max != nil) {
		options = append(
			options,
			q.Where(search.TorrentContentSeedersRangeCriteria(p.SeedersRange.Min, p.SeedersRange.Max)),
		)
	}

	if p.PublishedRange != nil {
		from, to, rangeErr := ResolvePublishedAtRange(p.PublishedRange, now)
		if rangeErr != nil {
			return nil, rangeErr
		}

		if from != nil || to != nil {
			options = append(options, q.Where(search.TorrentContentPublishedAtRangeCriteria(from, to)))
		}
	}

	orderMap, orderErr := buildOrderBy(p.OrderBy, hasQuery)
	if orderErr != nil {
		return nil, orderErr
	}

	options = append(options, search.TorrentContentFullOrderBy(orderMap).Option())

	return options, nil
}

func searchScopeWeight(scope string) string {
	switch scope {
	case searchScopeName:
		return "A"
	case searchScopeFiles:
		return "D"
	default:
		return ""
	}
}

func buildFacets(p Params) []q.Facet {
	var qFacets []q.Facet

	if p.ContentType != nil && *p.ContentType != "" {
		qFacets = append(qFacets, search.TorrentContentTypeFacet(q.FacetHasFilter(facetFilterFromSlice([]string{
			*p.ContentType,
		}))))
	}

	if len(p.Facets.TorrentSource) > 0 {
		qFacets = append(qFacets, search.TorrentSourceFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.TorrentSource),
		)))
	}

	if len(p.Facets.TorrentTag) > 0 {
		qFacets = append(qFacets, search.TorrentTagsFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.TorrentTag),
		)))
	}

	if len(p.Facets.FileType) > 0 {
		qFacets = append(qFacets, search.TorrentFileTypeFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.FileType),
		)))
	}

	if len(p.Facets.Language) > 0 {
		qFacets = append(qFacets, search.TorrentContentLanguageFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.Language),
		)))
	}

	if len(p.Facets.Genre) > 0 {
		qFacets = append(qFacets, search.TorrentContentGenreFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.Genre),
		)))
	}

	if len(p.Facets.VideoResolution) > 0 {
		qFacets = append(qFacets, search.VideoResolutionFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.VideoResolution),
		)))
	}

	if len(p.Facets.VideoSource) > 0 {
		qFacets = append(qFacets, search.VideoSourceFacet(q.FacetHasFilter(
			facetFilterFromSlice(p.Facets.VideoSource),
		)))
	}

	return qFacets
}

func facetFilterFromSlice(values []string) q.FacetFilter {
	filter := make(q.FacetFilter, len(values))
	for _, v := range values {
		filter[v] = struct{}{}
	}

	return filter
}

func buildOrderBy(
	ob *OrderBy,
	hasQuery bool,
) (maps.InsertMap[search.TorrentContentOrderBy, search.OrderDirection], error) {
	orderMap := maps.NewInsertMap[search.TorrentContentOrderBy, search.OrderDirection]()

	if ob != nil && ob.Field != "" {
		field, err := search.ParseTorrentContentOrderBy(ob.Field)
		if err != nil {
			return orderMap, fmt.Errorf("%w: invalid orderBy field %q", ErrInvalidInput, ob.Field)
		}

		if field != search.TorrentContentOrderByRelevance || hasQuery {
			dir := search.OrderDirectionAscending
			if ob.Descending {
				dir = search.OrderDirectionDescending
			}

			orderMap.Set(field, dir)

			return orderMap, nil
		}
	}

	orderMap.Set(search.TorrentContentOrderByPublishedAt, search.OrderDirectionDescending)

	return orderMap, nil
}

var (
	ErrNotFound     = errors.New("saved search not found")
	ErrInvalidInput = errors.New("invalid saved search input")
	ErrSlugTaken    = errors.New("saved search slug is already in use")
)
