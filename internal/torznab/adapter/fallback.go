package adapter

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
)

const (
	minFallbackCandidateLimit = 50
	maxFallbackCandidateLimit = 200
)

var (
	leadingBracketPrefixRe = regexp.MustCompile(`^(?:\[[^\]]+\]\s*)+`)
	seasonEpisodeRe        = regexp.MustCompile(`(?i)\bS(\d{1,2})[._ -]*E(\d{1,4})(?:\s*-\s*E?(\d{1,4}))?`)
	altSeasonEpisodeRe     = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{2,4})\b`)
	seasonWordPackRe       = regexp.MustCompile(
		`(?i)\b(?:season|temporada|staffel|saison|stagione|sezon)[._ -]*(\d{1,2})\b`,
	)
	shortSeasonPackRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])S(\d{1,2})(?:[^a-z0-9e]|$)`)
	animeEpisodeRe    = regexp.MustCompile(`(?:^|\s)-\s*(\d{1,3})(?:v\d+)?(?:\s|\(|\[|\.|$)`)
)

type fallbackTarget struct {
	titles      []string
	year        model.Year
	contentType model.ContentType
}

func (a Adapter) rescueUnlinkedIDResults(
	ctx context.Context,
	req torznab.SearchRequest,
	primary search.TorrentContentResult,
) search.TorrentContentResult {
	if !shouldRunFallbackTitleSearch(req, primary) {
		return primary
	}

	target, ok := a.resolveFallbackContent(ctx, req, primary)
	if !ok || len(target.titles) == 0 {
		return primary
	}

	remaining := int(effectiveLimit(req)) - len(primary.Items)
	if remaining <= 0 {
		return primary
	}

	opts := buildFallbackQueryOptions(req, target, remaining)

	candidates, err := a.search.TorrentContent(ctx, opts...)
	if err != nil {
		return primary
	}

	seen := make(map[protocol.ID]struct{}, len(primary.Items))
	for _, item := range primary.Items {
		seen[item.InfoHash] = struct{}{}
	}

	for _, item := range candidates.Items {
		if _, exists := seen[item.InfoHash]; exists {
			continue
		}

		if !matchesFallbackCandidate(item, req, target) {
			continue
		}

		seen[item.InfoHash] = struct{}{}

		if !item.ContentType.Valid && target.contentType != "" {
			item.ContentType = model.NewNullContentType(target.contentType)
		}

		primary.Items = append(primary.Items, item)
		if len(primary.Items) >= int(effectiveLimit(req)) {
			break
		}
	}

	return primary
}

func shouldRunFallbackTitleSearch(req torznab.SearchRequest, primary search.TorrentContentResult) bool {
	if !req.Profile.FallbackTitleSearch {
		return false
	}

	if !req.IMDBID.Valid && !req.TMDBID.Valid && !req.TVDBID.Valid {
		return false
	}

	if strings.TrimSpace(req.Query) != "" {
		return false
	}

	if req.Offset.Valid && req.Offset.Uint > 0 {
		return false
	}

	limit := int(effectiveLimit(req))

	return limit > 0 && len(primary.Items) < limit
}

func (a Adapter) resolveFallbackContent(
	ctx context.Context,
	req torznab.SearchRequest,
	primary search.TorrentContentResult,
) (fallbackTarget, bool) {
	defaultType := idSearchContentType(req.Type)

	for _, item := range primary.Items {
		titles := extractContentTitles(item.Content)
		if len(titles) > 0 {
			ct := item.Content.Type
			if ct == "" {
				ct = defaultType
			}

			return fallbackTarget{
				titles:      titles,
				year:        item.Content.ReleaseYear,
				contentType: ct,
			}, true
		}
	}

	idType := defaultType

	var refs []model.ContentRef

	if req.TMDBID.Valid {
		refs = append(refs, model.ContentRef{
			Type:   idType,
			Source: model.SourceTmdb,
			ID:     req.TMDBID.String,
		})
	}

	if req.IMDBID.Valid {
		imdbID := req.IMDBID.String
		if !strings.HasPrefix(imdbID, "tt") {
			imdbID = "tt" + imdbID
		}

		refs = append(refs, model.ContentRef{
			Type:   idType,
			Source: model.SourceImdb,
			ID:     imdbID,
		})
	}

	if req.TVDBID.Valid {
		refs = append(refs, model.ContentRef{
			Type:   idType,
			Source: model.SourceTvdb,
			ID:     req.TVDBID.String,
		})
	}

	if len(refs) == 0 {
		return fallbackTarget{}, false
	}

	contentResult, err := a.search.Content(
		ctx,
		query.Where(search.ContentIdentifierCriteria(refs...)),
		query.Limit(1),
		query.WithTotalCount(false),
	)
	if err != nil || len(contentResult.Items) == 0 {
		return fallbackTarget{}, false
	}

	content := contentResult.Items[0].Content
	titles := extractContentTitles(content)

	if len(titles) == 0 {
		return fallbackTarget{}, false
	}

	ct := content.Type
	if ct == "" {
		ct = defaultType
	}

	return fallbackTarget{
		titles:      titles,
		year:        content.ReleaseYear,
		contentType: ct,
	}, true
}

func extractContentTitles(content model.Content) []string {
	var titles []string

	addTitle := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}

		for _, existing := range titles {
			if strings.EqualFold(existing, trimmed) {
				return
			}
		}

		titles = append(titles, trimmed)
	}

	addTitle(content.Title)

	if content.OriginalTitle.Valid {
		addTitle(content.OriginalTitle.String)
	}

	return titles
}

func buildFallbackQueryOptions(
	req torznab.SearchRequest,
	target fallbackTarget,
	remaining int,
) []query.Option {
	candidateLimit := min(max(remaining*3, minFallbackCandidateLimit), maxFallbackCandidateLimit)

	searchText := target.titles[0]
	if req.Type == torznab.FunctionTV && req.EpisodeDate.IsValid() {
		searchText += fmt.Sprintf(
			" \"%04d %02d %02d\"",
			req.EpisodeDate.Year,
			req.EpisodeDate.Month,
			req.EpisodeDate.Day,
		)
	}

	options := []query.Option{
		search.TorrentContentDefaultOption(),
		query.WithTotalCount(false),
		query.Where(search.TorrentContentUnlinkedCriteria()),
		query.SearchString(searchText),
		query.Limit(uint(candidateLimit)),
	}

	if target.contentType != "" {
		options = append(options, query.Where(search.TorrentContentTypeOrUnknownCriteria(target.contentType)))
	}

	if req.Profile.DisableOrderByRelevance {
		options = append(options, query.OrderBy(
			search.TorrentContentOrderByPublishedAt.Clauses(search.OrderDirectionDescending)...,
		))
	} else {
		options = append(options, query.OrderBy(
			search.TorrentContentOrderByRelevance.Clauses(search.OrderDirectionDescending)...,
		))
	}

	return appendProfileFilterOptions(options, req.Profile)
}

func matchesFallbackCandidate(
	item search.TorrentContentResultItem,
	req torznab.SearchRequest,
	target fallbackTarget,
) bool {
	if item.ContentType.Valid && target.contentType != "" && item.ContentType.ContentType != target.contentType {
		return false
	}

	rawName := strings.TrimSpace(item.Torrent.Name)
	strippedName := strings.TrimSpace(leadingBracketPrefixRe.ReplaceAllString(rawName, ""))

	matchedTitle, ok := matchTitlePrefix(strippedName, target.titles)
	if !ok {
		return false
	}

	if target.contentType == model.ContentTypeMovie && !target.year.IsNil() {
		if !matchesMovieYear(strippedName, matchedTitle, int(target.year)) {
			return false
		}
	}

	if req.Type == torznab.FunctionTV && req.Season.Valid {
		if !matchesTVSeasonEpisode(item, strippedName, req.Season.Int, req.Episode) {
			return false
		}
	}

	return true
}

func matchTitlePrefix(candidateName string, expectedTitles []string) (string, bool) {
	normCandidate := normalizeTitleToken(candidateName)
	if normCandidate == "" {
		return "", false
	}

	for _, title := range expectedTitles {
		normTitle := normalizeTitleToken(title)
		if normTitle == "" {
			continue
		}

		if normCandidate == normTitle || strings.HasPrefix(normCandidate, normTitle+" ") {
			return normTitle, true
		}
	}

	return "", false
}

func normalizeTitleToken(input string) string {
	var b strings.Builder

	b.Grow(len(input))

	prevSpace := true

	for _, r := range strings.ToLower(strings.TrimSpace(input)) {
		if r == '\'' || r == '’' {
			continue
		}

		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			_, _ = b.WriteRune(r)

			prevSpace = false
		} else if !prevSpace {
			_ = b.WriteByte(' ')

			prevSpace = true
		}
	}

	return strings.TrimSpace(b.String())
}

func matchesMovieYear(strippedName string, matchedNormTitle string, expectedYear int) bool {
	normFull := normalizeTitleToken(strippedName)
	rest := strings.TrimSpace(strings.TrimPrefix(normFull, matchedNormTitle))

	var years []int

	for tok := range strings.FieldsSeq(rest) {
		if len(tok) != 4 {
			continue
		}

		y, err := strconv.Atoi(tok)
		if err != nil || y < 1900 || y > 2100 {
			continue
		}

		years = append(years, y)
	}

	if len(years) == 0 {
		return true
	}

	for _, y := range years {
		diff := y - expectedYear
		if diff >= -1 && diff <= 1 {
			return true
		}
	}

	return false
}

func matchesTVSeasonEpisode(
	item search.TorrentContentResultItem,
	strippedName string,
	reqSeason int,
	reqEpisode model.NullInt,
) bool {
	if len(item.Episodes) > 0 {
		seasonEps, hasSeason := item.Episodes[reqSeason]
		if !hasSeason {
			return false
		}

		if !reqEpisode.Valid || len(seasonEps) == 0 {
			return true
		}

		_, hasEpisode := seasonEps[reqEpisode.Int]

		return hasEpisode
	}

	return matchNameSeasonEpisode(strippedName, reqSeason, reqEpisode)
}

func matchNameSeasonEpisode(name string, reqSeason int, reqEpisode model.NullInt) bool {
	if m := seasonEpisodeRe.FindStringSubmatch(name); len(m) >= 3 {
		season, err1 := strconv.Atoi(m[1])
		epStart, err2 := strconv.Atoi(m[2])

		if err1 != nil || err2 != nil || season != reqSeason {
			return false
		}

		if !reqEpisode.Valid {
			return true
		}

		if len(m) >= 4 && m[3] != "" {
			if epEnd, err3 := strconv.Atoi(m[3]); err3 == nil && epEnd >= epStart {
				return reqEpisode.Int >= epStart && reqEpisode.Int <= epEnd
			}
		}

		return epStart == reqEpisode.Int
	}

	if m := altSeasonEpisodeRe.FindStringSubmatch(name); len(m) >= 3 {
		season, err1 := strconv.Atoi(m[1])
		ep, err2 := strconv.Atoi(m[2])

		if err1 != nil || err2 != nil || season != reqSeason {
			return false
		}

		return !reqEpisode.Valid || ep == reqEpisode.Int
	}

	if m := seasonWordPackRe.FindStringSubmatch(name); len(m) >= 2 {
		season, err := strconv.Atoi(m[1])
		return err == nil && season == reqSeason
	}

	if m := shortSeasonPackRe.FindStringSubmatch(name); len(m) >= 2 {
		season, err := strconv.Atoi(m[1])
		return err == nil && season == reqSeason
	}

	if reqSeason == 1 {
		if m := animeEpisodeRe.FindStringSubmatch(name); len(m) >= 2 {
			ep, err := strconv.Atoi(m[1])
			return err == nil && (!reqEpisode.Valid || ep == reqEpisode.Int)
		}
	}

	return false
}
