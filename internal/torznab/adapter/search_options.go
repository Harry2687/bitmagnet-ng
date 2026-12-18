package adapter

import (
	"fmt"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
)

func searchRequestToQueryOptions(r torznab.SearchRequest) ([]query.Option, error) {
	var options []query.Option

	switch r.Type {
	case torznab.FunctionSearch:
	case torznab.FunctionMovie:
		options = append(options, query.Where(search.TorrentContentTypeCriteria(model.ContentTypeMovie)))
	case torznab.FunctionTV:
		options = append(options, query.Where(search.TorrentContentTypeCriteria(model.ContentTypeTvShow)))

		if r.Season.Valid {
			episodes := make(model.Episodes)
			if r.Episode.Valid {
				episodes = episodes.AddEpisode(r.Season.Int, r.Episode.Int)
			} else {
				episodes = episodes.AddSeason(r.Season.Int)
			}

			options = append(options, query.Where(search.TorrentContentEpisodesCriteria(episodes)))
		}
	case torznab.FunctionMusic:
		options = append(options, query.Where(search.TorrentContentTypeCriteria(model.ContentTypeMusic)))
	case torznab.FunctionBook:
		options = append(options, query.Where(search.TorrentContentTypeCriteria(
			model.ContentTypeEbook,
			model.ContentTypeComic,
			model.ContentTypeAudiobook,
		)))
	default:
		return nil, torznab.Error{
			Code:        202,
			Description: fmt.Sprintf("no such function (%s)", r.Type),
		}
	}

	effectiveQuery := strings.TrimSpace(r.Query)

	if r.Type == torznab.FunctionTV && r.EpisodeDate.IsValid() {
		datePhrase := fmt.Sprintf(
			"\"%04d %02d %02d\"",
			r.EpisodeDate.Year,
			r.EpisodeDate.Month,
			r.EpisodeDate.Day,
		)
		if effectiveQuery != "" {
			effectiveQuery += " " + datePhrase
		} else {
			effectiveQuery = datePhrase
		}
	}

	var orderCols []query.OrderByColumn

	if r.Type == torznab.FunctionTV && r.Season.Valid && !r.Episode.Valid && r.Profile.PacksFirst {
		orderCols = append(orderCols, search.TorrentContentOrderBySeasonPackFirst(r.Season.Int))
	}

	if effectiveQuery != "" {
		order := search.TorrentContentOrderByRelevance
		if r.Profile.DisableOrderByRelevance {
			order = search.TorrentContentOrderByPublishedAt
		}

		options = append(options, query.SearchString(effectiveQuery))
		orderCols = append(orderCols, order.Clauses(search.OrderDirectionDescending)...)
	} else if len(orderCols) > 0 {
		orderCols = append(
			orderCols,
			search.TorrentContentOrderByPublishedAt.Clauses(search.OrderDirectionDescending)...,
		)
	}

	if len(orderCols) > 0 {
		options = append(options, query.OrderBy(orderCols...))
	}

	var catsCriteria []query.Criteria

	for _, cat := range r.Cats {
		var catCriteria []query.Criteria

		switch {
		case torznab.CategoryMovies.Has(cat):
			if r.Type != torznab.FunctionMovie || torznab.CategoryMovies.ID == cat {
				catCriteria = append(
					catCriteria,
					search.TorrentContentTypeCriteria(model.ContentTypeMovie),
				)
			}

			switch cat {
			case torznab.CategoryMoviesSD.ID:
				catCriteria = append(
					catCriteria,
					search.VideoResolutionCriteria(model.VideoResolutionV480p),
				)
			case torznab.CategoryMoviesHD.ID:
				catCriteria = append(catCriteria, search.VideoResolutionCriteria(
					model.VideoResolutionV720p,
					model.VideoResolutionV1080p,
					model.VideoResolutionV1440p,
					model.VideoResolutionV2160p,
				))
			case torznab.CategoryMoviesUHD.ID:
				catCriteria = append(
					catCriteria,
					search.VideoResolutionCriteria(model.VideoResolutionV2160p),
				)
			case torznab.CategoryMovies3D.ID:
				catCriteria = append(catCriteria, search.Video3DCriteria(
					model.Video3DV3D,
					model.Video3DV3DSBS,
					model.Video3DV3DOU,
				))
			}
		case torznab.CategoryTV.Has(cat):
			if r.Type != torznab.FunctionTV || torznab.CategoryTV.ID == cat {
				catCriteria = append(
					catCriteria,
					search.TorrentContentTypeCriteria(model.ContentTypeTvShow),
				)
			}

			switch cat {
			case torznab.CategoryTVSD.ID:
				catCriteria = append(
					catCriteria,
					search.VideoResolutionCriteria(model.VideoResolutionV480p),
				)
			case torznab.CategoryTVHD.ID:
				catCriteria = append(catCriteria, search.VideoResolutionCriteria(
					model.VideoResolutionV720p,
					model.VideoResolutionV1080p,
					model.VideoResolutionV1440p,
					model.VideoResolutionV2160p,
				))
			case torznab.CategoryTVUHD.ID:
				catCriteria = append(
					catCriteria,
					search.VideoResolutionCriteria(model.VideoResolutionV2160p),
				)
			}
		case torznab.CategoryXXX.Has(cat):
			catCriteria = append(catCriteria, search.TorrentContentTypeCriteria(model.ContentTypeXxx))
		case torznab.CategoryPC.Has(cat):
			catCriteria = append(catCriteria,
				search.TorrentContentTypeCriteria(model.ContentTypeSoftware, model.ContentTypeGame))
		case torznab.CategoryAudioAudiobook.Has(cat):
			catCriteria = append(catCriteria, search.TorrentContentTypeCriteria(model.ContentTypeAudiobook))
		case torznab.CategoryAudio.Has(cat):
			catCriteria = append(catCriteria, search.TorrentContentTypeCriteria(model.ContentTypeMusic))
		case torznab.CategoryBooksComics.Has(cat):
			catCriteria = append(catCriteria, search.TorrentContentTypeCriteria(model.ContentTypeComic))
		case torznab.CategoryBooks.Has(cat):
			catCriteria = append(catCriteria, search.TorrentContentTypeCriteria(
				model.ContentTypeEbook,
				model.ContentTypeComic,
				model.ContentTypeAudiobook,
			))
		}

		if len(catCriteria) > 0 {
			catsCriteria = append(catsCriteria, query.And(catCriteria...))
		}
	}

	if len(catsCriteria) > 0 {
		options = append(options, query.Where(query.Or(catsCriteria...)))
	}

	hasIDFilter := false
	idContentType := idSearchContentType(r.Type)

	if r.IMDBID.Valid {
		imdbID := r.IMDBID.String
		if !strings.HasPrefix(imdbID, "tt") {
			imdbID = "tt" + imdbID
		}

		options = append(
			options,
			query.Where(search.TorrentContentAlternativeIdentifierCriteria(model.ContentRef{
				Type:   idContentType,
				Source: model.SourceImdb,
				ID:     imdbID,
			})),
		)
		hasIDFilter = true
	}

	if r.TMDBID.Valid {
		options = append(options, query.Where(search.TorrentContentCanonicalIdentifierCriteria(model.ContentRef{
			Type:   idContentType,
			Source: model.SourceTmdb,
			ID:     r.TMDBID.String,
		})))
		hasIDFilter = true
	}

	if r.TVDBID.Valid {
		options = append(
			options,
			query.Where(search.TorrentContentAlternativeIdentifierCriteria(model.ContentRef{
				Type:   idContentType,
				Source: model.SourceTvdb,
				ID:     r.TVDBID.String,
			})),
		)
		hasIDFilter = true
	}

	if hasIDFilter {
		options = append(options, query.TryCte(true))
	}

	limit := effectiveLimit(r)

	options = append(options, query.Limit(limit))
	if r.Offset.Valid {
		options = append(options, query.Offset(r.Offset.Uint))
	}

	options = appendProfileFilterOptions(options, r.Profile)

	return options, nil
}

func effectiveLimit(r torznab.SearchRequest) uint {
	limit := r.Profile.DefaultLimit
	if r.Limit.Valid {
		limit = r.Limit.Uint
		if limit > r.Profile.MaxLimit {
			limit = r.Profile.MaxLimit
		}
	}

	return limit
}

func appendProfileFilterOptions(options []query.Option, profile torznab.Profile) []query.Option {
	if len(profile.Tags) > 0 {
		options = append(options, query.Where(search.TorrentTagCriteria(profile.Tags...)))
	}

	if len(profile.RequiredTags) > 0 {
		options = append(options, query.Where(search.TorrentRequiredTagsCriteria(profile.RequiredTags...)))
	}

	if len(profile.ExcludedTags) > 0 {
		options = append(options, query.Where(search.TorrentTagNotCriteria(profile.ExcludedTags...)))
	}

	if profile.MinSeeders != nil {
		options = append(
			options,
			query.Where(search.TorrentContentSeedersRangeCriteria(profile.MinSeeders, nil)),
		)
	}

	return options
}

func idSearchContentType(reqType string) model.ContentType {
	switch reqType {
	case torznab.FunctionMovie:
		return model.ContentTypeMovie
	case torznab.FunctionTV:
		return model.ContentTypeTvShow
	default:
		return ""
	}
}
