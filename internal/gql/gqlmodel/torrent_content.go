package gqlmodel

import (
	"context"
	"errors"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/fts"
	q "github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

type TorrentContentQuery struct {
	TorrentContentSearch search.TorrentContentSearch
}

type TorrentContent struct {
	ID                string
	InfoHash          protocol.ID
	ContentType       model.NullContentType
	ContentSource     model.NullString
	ContentID         model.NullString
	Title             string
	Languages         []model.Language `json:"omitempty"`
	Episodes          *Episodes
	VideoResolution   model.NullVideoResolution
	VideoSource       model.NullVideoSource
	VideoCodec        model.NullVideoCodec
	Video3D           model.NullVideo3D
	VideoModifier     model.NullVideoModifier
	ReleaseGroup      model.NullString
	SearchString      string
	Seeders           model.NullUint
	Leechers          model.NullUint
	PeersUpdatedAt    *time.Time
	PublishedAt       time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Torrent           model.Torrent
	Content           *model.Content
	MatchedFiles      []model.TorrentFile
	MatchedFilesCount uint
}

type Episodes struct {
	Label   string
	Seasons []model.Season `json:"omitempty"`
}

func NewTorrentContentFromResultItem(item search.TorrentContentResultItem) TorrentContent {
	c := TorrentContent{
		ID:                item.ID,
		InfoHash:          item.InfoHash,
		ContentType:       item.ContentType,
		ContentSource:     item.ContentSource,
		ContentID:         item.ContentID,
		Title:             item.Title(),
		VideoResolution:   item.VideoResolution,
		VideoSource:       item.VideoSource,
		VideoCodec:        item.VideoCodec,
		Video3D:           item.Video3D,
		VideoModifier:     item.VideoModifier,
		ReleaseGroup:      item.ReleaseGroup,
		Seeders:           item.Seeders,
		Leechers:          item.Leechers,
		PeersUpdatedAt:    item.Torrent.PeersUpdatedAt(),
		PublishedAt:       item.PublishedAt,
		CreatedAt:         item.CreatedAt,
		UpdatedAt:         item.UpdatedAt,
		Torrent:           item.Torrent,
		MatchedFiles:      item.MatchedFiles,
		MatchedFilesCount: item.MatchedFilesCount,
	}
	if item.Content.ID != "" {
		c.Content = &item.Content
	}

	languages := item.Languages.Slice()
	if len(languages) > 0 {
		c.Languages = languages
	}

	if len(item.Episodes) > 0 {
		c.Episodes = &Episodes{
			Label:   item.Episodes.String(),
			Seasons: item.Episodes.SeasonEntries(),
		}
	}

	return c
}

type TorrentSourceInfo struct {
	Key      string
	Name     string
	ImportID model.NullString
	Seeders  model.NullUint
	Leechers model.NullUint
}

func TorrentSourceInfosFromTorrent(t model.Torrent) []TorrentSourceInfo {
	sources := make([]TorrentSourceInfo, 0, len(t.Sources))

	for _, s := range t.Sources {
		sources = append(sources, TorrentSourceInfo{
			Key:      s.Source,
			Name:     s.TorrentSource.Name,
			ImportID: s.ImportID,
			Seeders:  s.Seeders,
			Leechers: s.Leechers,
		})
	}

	return sources
}

type TorrentContentSearchQueryInput struct {
	q.SearchParams
	SearchScope      graphql.Omittable[*gen.TorrentContentSearchScope]
	PartialMatch     graphql.Omittable[*bool]
	Facets           *gen.TorrentContentFacetsInput
	SizeRange        graphql.Omittable[*gen.IntRangeInput]
	SeedersRange     graphql.Omittable[*gen.IntRangeInput]
	PublishedAtRange graphql.Omittable[*gen.DateTimeRangeInput]
	OrderBy          []gen.TorrentContentOrderByInput
	InfoHashes       graphql.Omittable[[]protocol.ID]
}

type TorrentContentSearchResult struct {
	TotalCount           uint
	TotalCountIsEstimate bool
	HasNextPage          bool
	Items                []TorrentContent
	Aggregations         gen.TorrentContentAggregations
}

func (t TorrentContentQuery) Search(
	ctx context.Context,
	input TorrentContentSearchQueryInput,
) (TorrentContentSearchResult, error) {
	input.SearchParams = clampSearchParams(input.SearchParams)

	options := []q.Option{
		q.DefaultOption(),
		search.TorrentContentCoreJoins(),
		search.HydrateTorrentContentContent(),
		search.HydrateTorrentContentTorrent(),
	}
	options = append(options, input.Option())
	hasQueryString := input.QueryString.Valid

	filterOptions, fileTerms, filterErr := buildTorrentContentFilterOptions(input, true)
	if filterErr != nil {
		return TorrentContentSearchResult{}, filterErr
	}

	options = append(options, filterOptions...)

	if len(fileTerms) > 0 {
		options = append(
			options,
			search.HydrateTorrentContentMatchedFiles(
				fileTerms,
				search.DefaultMaxMatchedFilesPerTorrent,
			),
		)
	}

	fullOrderBy := maps.NewInsertMap[search.TorrentContentOrderBy, search.OrderDirection]()

	for _, ob := range input.OrderBy {
		if ob.Field == gen.TorrentContentOrderByFieldRelevance && !hasQueryString {
			continue
		}

		direction := search.OrderDirectionAscending
		if desc, ok := ob.Descending.ValueOK(); ok && *desc {
			direction = search.OrderDirectionDescending
		}

		field, err := search.ParseTorrentContentOrderBy(ob.Field.String())
		if err != nil {
			return TorrentContentSearchResult{}, err
		}

		fullOrderBy.Set(field, direction)
	}

	options = append(options, search.TorrentContentFullOrderBy(fullOrderBy).Option())

	result, resultErr := t.TorrentContentSearch.TorrentContent(ctx, options...)
	if resultErr != nil {
		return TorrentContentSearchResult{}, resultErr
	}

	return transformTorrentContentSearchResult(result)
}

func buildTorrentContentFilterOptions(
	input TorrentContentSearchQueryInput,
	includeAggregations bool,
) ([]q.Option, []string, error) {
	var (
		options   []q.Option
		fileTerms []string
	)

	if input.QueryString.Valid {
		scope := resolveSearchScope(input.SearchScope)
		defaultWeight := searchScopeWeight(scope)
		partialMatch := resolveBoolOption(input.PartialMatch)

		options = append(options, q.SearchStringWithOptions(
			input.QueryString.String,
			fts.QueryOptions{
				DefaultWeight: defaultWeight,
				PrefixMatch:   partialMatch,
			},
		))

		fileTerms = fts.ExtractFileMatchTerms(input.QueryString.String, defaultWeight)
		if scope == gen.TorrentContentSearchScopeFiles && len(fileTerms) > 0 {
			options = append(options, q.Where(search.TorrentContentFilesMatchCriteria(fileTerms)))
		}
	}

	if input.Facets != nil {
		facetsInput := *input.Facets
		if !includeAggregations {
			facetsInput = stripFacetAggregations(facetsInput)
		}

		options = append(options, torrentContentFacetsOption(facetsInput))
	}

	if infoHashes, ok := input.InfoHashes.ValueOK(); ok {
		options = append(options, q.Where(search.TorrentContentInfoHashCriteria(infoHashes...)))
	}

	if sizeRange, ok := input.SizeRange.ValueOK(); ok && sizeRange != nil {
		minBytes, maxBytes, rangeErr := parseUintRangeInput(*sizeRange)
		if rangeErr != nil {
			return nil, nil, rangeErr
		}

		if minBytes != nil || maxBytes != nil {
			options = append(options, q.Where(search.TorrentContentSizeRangeCriteria(minBytes, maxBytes)))
		}
	}

	if seedersRange, ok := input.SeedersRange.ValueOK(); ok && seedersRange != nil {
		minSeeders, maxSeeders, rangeErr := parseUintRangeInput(*seedersRange)
		if rangeErr != nil {
			return nil, nil, rangeErr
		}

		if minSeeders != nil || maxSeeders != nil {
			options = append(
				options,
				q.Where(search.TorrentContentSeedersRangeCriteria(minSeeders, maxSeeders)),
			)
		}
	}

	if publishedAtRange, ok := input.PublishedAtRange.ValueOK(); ok && publishedAtRange != nil {
		var from, to *time.Time

		if v, ok := publishedAtRange.From.ValueOK(); ok && v != nil {
			from = v
		}

		if v, ok := publishedAtRange.To.ValueOK(); ok && v != nil {
			to = v
		}

		if from != nil || to != nil {
			options = append(options, q.Where(search.TorrentContentPublishedAtRangeCriteria(from, to)))
		}
	}

	return options, fileTerms, nil
}

func stripFacetAggregations(input gen.TorrentContentFacetsInput) gen.TorrentContentFacetsInput {
	out := input

	if v, ok := out.ContentType.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.ContentType = graphql.OmittableOf(&cp)
	}

	if v, ok := out.TorrentSource.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.TorrentSource = graphql.OmittableOf(&cp)
	}

	if v, ok := out.TorrentTag.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.TorrentTag = graphql.OmittableOf(&cp)
	}

	if v, ok := out.TorrentFileType.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.TorrentFileType = graphql.OmittableOf(&cp)
	}

	if v, ok := out.Language.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.Language = graphql.OmittableOf(&cp)
	}

	if v, ok := out.Genre.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.Genre = graphql.OmittableOf(&cp)
	}

	if v, ok := out.ReleaseYear.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.ReleaseYear = graphql.OmittableOf(&cp)
	}

	if v, ok := out.VideoResolution.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.VideoResolution = graphql.OmittableOf(&cp)
	}

	if v, ok := out.VideoSource.ValueOK(); ok && v != nil {
		cp := *v
		cp.Aggregate = graphql.Omittable[*bool]{}
		out.VideoSource = graphql.OmittableOf(&cp)
	}

	return out
}

func torrentContentFacetsOption(input gen.TorrentContentFacetsInput) q.Option {
	var qFacets []q.Facet
	if contentType, ok := input.ContentType.ValueOK(); ok {
		qFacets = append(qFacets, torrentContentTypeFacet(*contentType))
	}

	if torrentSource, ok := input.TorrentSource.ValueOK(); ok {
		qFacets = append(qFacets, torrentSourceFacet(*torrentSource))
	}

	if torrentTag, ok := input.TorrentTag.ValueOK(); ok {
		qFacets = append(qFacets, torrentTagFacet(*torrentTag))
	}

	if torrentFileType, ok := input.TorrentFileType.ValueOK(); ok {
		qFacets = append(qFacets, torrentFileTypeFacet(*torrentFileType))
	}

	if language, ok := input.Language.ValueOK(); ok {
		qFacets = append(qFacets, languageFacet(*language))
	}

	if genre, ok := input.Genre.ValueOK(); ok {
		qFacets = append(qFacets, genreFacet(*genre))
	}

	if releaseYear, ok := input.ReleaseYear.ValueOK(); ok {
		qFacets = append(qFacets, releaseYearFacet(*releaseYear))
	}

	if videoResolution, ok := input.VideoResolution.ValueOK(); ok {
		qFacets = append(qFacets, videoResolutionFacet(*videoResolution))
	}

	if videoSource, ok := input.VideoSource.ValueOK(); ok {
		qFacets = append(qFacets, videoSourceFacet(*videoSource))
	}

	return q.WithFacet(qFacets...)
}

var errNegativeRangeBound = errors.New("range filter bound must be non-negative")

func resolveSearchScope(input graphql.Omittable[*gen.TorrentContentSearchScope]) gen.TorrentContentSearchScope {
	if v, ok := input.ValueOK(); ok && v != nil && v.IsValid() {
		return *v
	}

	return gen.TorrentContentSearchScopeAll
}

func searchScopeWeight(scope gen.TorrentContentSearchScope) string {
	switch scope {
	case gen.TorrentContentSearchScopeName:
		return "A"
	case gen.TorrentContentSearchScopeFiles:
		return "D"
	default:
		return ""
	}
}

func resolveBoolOption(input graphql.Omittable[*bool]) bool {
	if v, ok := input.ValueOK(); ok && v != nil {
		return *v
	}

	return false
}

func parseUintRangeInput(input gen.IntRangeInput) (minVal, maxVal *uint, err error) {
	if v, ok := input.Min.ValueOK(); ok && v != nil {
		if *v < 0 {
			return nil, nil, errNegativeRangeBound
		}

		u := uint(*v)
		minVal = &u
	}

	if v, ok := input.Max.ValueOK(); ok && v != nil {
		if *v < 0 {
			return nil, nil, errNegativeRangeBound
		}

		u := uint(*v)
		maxVal = &u
	}

	return minVal, maxVal, nil
}

func transformTorrentContentSearchResult(
	result q.GenericResult[search.TorrentContentResultItem],
) (TorrentContentSearchResult, error) {
	aggs, aggsErr := transformTorrentContentAggregations(result.Aggregations)
	if aggsErr != nil {
		return TorrentContentSearchResult{}, aggsErr
	}

	items := make([]TorrentContent, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, NewTorrentContentFromResultItem(item))
	}

	return TorrentContentSearchResult{
		TotalCount:           result.TotalCount,
		TotalCountIsEstimate: result.TotalCountIsEstimate,
		HasNextPage:          result.HasNextPage,
		Items:                items,
		Aggregations:         aggs,
	}, nil
}

func transformTorrentContentAggregations(aggs q.Aggregations) (gen.TorrentContentAggregations, error) {
	var (
		result gen.TorrentContentAggregations
		err    error
	)

	result.ContentType, err = contentTypeAggs(aggs[search.TorrentContentTypeFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.TorrentSource, err = torrentSourceAggs(aggs[search.TorrentSourceFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.TorrentTag, err = torrentTagAggs(aggs[search.TorrentTagFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.TorrentFileType, err = torrentFileTypeAggs(aggs[search.TorrentFileTypeFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.Language, err = languageAggs(aggs[search.LanguageFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.Genre, err = genreAggs(aggs[search.ContentGenreFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.ReleaseYear, err = releaseYearAggs(aggs[search.ReleaseYearFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.VideoResolution, err = videoResolutionAggs(aggs[search.VideoResolutionFacetKey].Items)
	if err != nil {
		return result, err
	}

	result.VideoSource, err = videoSourceAggs(aggs[search.VideoSourceFacetKey].Items)
	if err != nil {
		return result, err
	}

	return result, nil
}
