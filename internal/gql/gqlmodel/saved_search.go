package gqlmodel

import (
	"context"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlmodel/gen"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
)

type SavedSearchQuery struct {
	SavedSearch savedsearch.Service
}

type SavedSearchMutation struct {
	SavedSearch savedsearch.Service
}

type SavedSearch struct {
	ID          string
	Name        string
	Slug        string
	QueryParams gen.SavedSearchParams
	FeedEnabled bool
	FeedLimit   uint
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type SavedSearchListResult struct {
	Items []SavedSearch
}

func (q SavedSearchQuery) List(ctx context.Context) (SavedSearchListResult, error) {
	rows, err := q.SavedSearch.List(ctx)
	if err != nil {
		return SavedSearchListResult{}, err
	}

	items := make([]SavedSearch, 0, len(rows))

	for _, row := range rows {
		items = append(items, toGQLSavedSearch(row))
	}

	return SavedSearchListResult{Items: items}, nil
}

func (m SavedSearchMutation) Create(
	ctx context.Context,
	input gen.SavedSearchCreateInput,
) (SavedSearch, error) {
	params, err := fromGQLSavedSearchParamsInput(input.QueryParams)
	if err != nil {
		return SavedSearch{}, err
	}

	createInput := savedsearch.CreateInput{
		Name:        input.Name,
		QueryParams: params,
	}

	if slug, ok := input.Slug.ValueOK(); ok && slug != nil {
		createInput.Slug = *slug
	}

	if feedEnabled, ok := input.FeedEnabled.ValueOK(); ok && feedEnabled != nil {
		createInput.FeedEnabled = *feedEnabled
	}

	if feedLimit, ok := input.FeedLimit.ValueOK(); ok && feedLimit != nil {
		if *feedLimit <= 0 {
			return SavedSearch{}, errNegativeRangeBound
		}

		u := uint(*feedLimit)
		createInput.FeedLimit = &u
	}

	created, createErr := m.SavedSearch.Create(ctx, createInput)
	if createErr != nil {
		return SavedSearch{}, createErr
	}

	return toGQLSavedSearch(created), nil
}

func (m SavedSearchMutation) Update(
	ctx context.Context,
	input gen.SavedSearchUpdateInput,
) (SavedSearch, error) {
	updateInput := savedsearch.UpdateInput{
		ID: input.ID,
	}

	if name, ok := input.Name.ValueOK(); ok && name != nil {
		updateInput.Name = name
	}

	if slug, ok := input.Slug.ValueOK(); ok && slug != nil {
		updateInput.Slug = slug
	}

	if qp, ok := input.QueryParams.ValueOK(); ok && qp != nil {
		params, err := fromGQLSavedSearchParamsInput(*qp)
		if err != nil {
			return SavedSearch{}, err
		}

		updateInput.QueryParams = &params
	}

	if feedEnabled, ok := input.FeedEnabled.ValueOK(); ok && feedEnabled != nil {
		updateInput.FeedEnabled = feedEnabled
	}

	if feedLimit, ok := input.FeedLimit.ValueOK(); ok && feedLimit != nil {
		if *feedLimit <= 0 {
			return SavedSearch{}, errNegativeRangeBound
		}

		u := uint(*feedLimit)
		updateInput.FeedLimit = &u
	}

	updated, updateErr := m.SavedSearch.Update(ctx, updateInput)
	if updateErr != nil {
		return SavedSearch{}, updateErr
	}

	return toGQLSavedSearch(updated), nil
}

func (m SavedSearchMutation) Delete(ctx context.Context, id string) (*string, error) {
	return nil, m.SavedSearch.Delete(ctx, id)
}

func fromGQLSavedSearchParamsInput(input gen.SavedSearchParamsInput) (savedsearch.Params, error) {
	var p savedsearch.Params

	if qs, ok := input.QueryString.ValueOK(); ok && qs != nil {
		p.QueryString = *qs
	}

	if scope, ok := input.SearchScope.ValueOK(); ok && scope != nil {
		p.SearchScope = scope.String()
	}

	if partial, ok := input.PartialMatch.ValueOK(); ok && partial != nil {
		p.PartialMatch = *partial
	}

	if ct, ok := input.ContentType.ValueOK(); ok && ct != nil {
		p.ContentType = ct
	}

	if sr, ok := input.SizeRange.ValueOK(); ok && sr != nil {
		minVal, maxVal, err := parseUintRangeInput(*sr)
		if err != nil {
			return savedsearch.Params{}, err
		}

		if minVal != nil || maxVal != nil {
			p.SizeRange = &savedsearch.NumericRange{Min: minVal, Max: maxVal}
		}
	}

	if sr, ok := input.SeedersRange.ValueOK(); ok && sr != nil {
		minVal, maxVal, err := parseUintRangeInput(*sr)
		if err != nil {
			return savedsearch.Params{}, err
		}

		if minVal != nil || maxVal != nil {
			p.SeedersRange = &savedsearch.NumericRange{Min: minVal, Max: maxVal}
		}
	}

	if pr, ok := input.PublishedRange.ValueOK(); ok && pr != nil {
		var pub savedsearch.PublishedRange

		if v, ok := pr.Preset.ValueOK(); ok && v != nil {
			pub.Preset = *v
		}

		if v, ok := pr.From.ValueOK(); ok && v != nil {
			pub.From = *v
		}

		if v, ok := pr.To.ValueOK(); ok && v != nil {
			pub.To = *v
		}

		if pub.Preset != "" || pub.From != "" || pub.To != "" {
			p.PublishedRange = &pub
		}
	}

	if facetsInput, ok := input.Facets.ValueOK(); ok && facetsInput != nil {
		if v, ok := facetsInput.Genre.ValueOK(); ok {
			p.Facets.Genre = v
		}

		if v, ok := facetsInput.Language.ValueOK(); ok {
			p.Facets.Language = v
		}

		if v, ok := facetsInput.FileType.ValueOK(); ok {
			p.Facets.FileType = v
		}

		if v, ok := facetsInput.TorrentSource.ValueOK(); ok {
			p.Facets.TorrentSource = v
		}

		if v, ok := facetsInput.TorrentTag.ValueOK(); ok {
			p.Facets.TorrentTag = v
		}

		if v, ok := facetsInput.VideoResolution.ValueOK(); ok {
			p.Facets.VideoResolution = v
		}

		if v, ok := facetsInput.VideoSource.ValueOK(); ok {
			p.Facets.VideoSource = v
		}
	}

	if ob, ok := input.OrderBy.ValueOK(); ok && ob != nil {
		desc := false

		if d, ok := ob.Descending.ValueOK(); ok && d != nil {
			desc = *d
		}

		p.OrderBy = &savedsearch.OrderBy{
			Field:      ob.Field.String(),
			Descending: desc,
		}
	}

	return p, nil
}

func toGQLSavedSearch(s savedsearch.SavedSearch) SavedSearch {
	return SavedSearch{
		ID:          s.ID,
		Name:        s.Name,
		Slug:        s.Slug,
		QueryParams: toGQLSavedSearchParams(s.QueryParams),
		FeedEnabled: s.FeedEnabled,
		FeedLimit:   s.FeedLimit,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.UpdatedAt,
	}
}

func toGQLSavedSearchParams(p savedsearch.Params) gen.SavedSearchParams {
	out := gen.SavedSearchParams{
		ContentType: p.ContentType,
		Facets: gen.SavedSearchFacets{
			Genre:           p.Facets.Genre,
			Language:        p.Facets.Language,
			FileType:        p.Facets.FileType,
			TorrentSource:   p.Facets.TorrentSource,
			TorrentTag:      p.Facets.TorrentTag,
			VideoResolution: p.Facets.VideoResolution,
			VideoSource:     p.Facets.VideoSource,
		},
	}

	if p.QueryString != "" {
		qs := p.QueryString
		out.QueryString = &qs
	}

	if p.SearchScope != "" {
		scope := gen.TorrentContentSearchScope(p.SearchScope)
		if scope.IsValid() {
			out.SearchScope = &scope
		}
	}

	if p.PartialMatch {
		pm := true
		out.PartialMatch = &pm
	}

	if p.SizeRange != nil {
		out.SizeRange = toGQLSavedSearchIntRange(p.SizeRange)
	}

	if p.SeedersRange != nil {
		out.SeedersRange = toGQLSavedSearchIntRange(p.SeedersRange)
	}

	if p.PublishedRange != nil {
		pr := &gen.SavedSearchPublishedRange{}

		if p.PublishedRange.Preset != "" {
			v := p.PublishedRange.Preset
			pr.Preset = &v
		}

		if p.PublishedRange.From != "" {
			v := p.PublishedRange.From
			pr.From = &v
		}

		if p.PublishedRange.To != "" {
			v := p.PublishedRange.To
			pr.To = &v
		}

		out.PublishedRange = pr
	}

	if p.OrderBy != nil && p.OrderBy.Field != "" {
		field := gen.TorrentContentOrderByField(p.OrderBy.Field)
		if field.IsValid() {
			out.OrderBy = &gen.SavedSearchOrderBy{
				Field:      field,
				Descending: p.OrderBy.Descending,
			}
		}
	}

	return out
}

func toGQLSavedSearchIntRange(r *savedsearch.NumericRange) *gen.SavedSearchIntRange {
	if r == nil || (r.Min == nil && r.Max == nil) {
		return nil
	}

	out := &gen.SavedSearchIntRange{}

	if r.Min != nil {
		v := int(*r.Min)
		out.Min = &v
	}

	if r.Max != nil {
		v := int(*r.Max)
		out.Max = &v
	}

	return out
}
