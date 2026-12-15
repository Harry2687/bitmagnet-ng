package parsers

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/keywords"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/regex"
	"github.com/hedhyw/rex/pkg/dialect"
	"github.com/hedhyw/rex/pkg/rex"
)

var titleTokens = []dialect.Token{
	rex.Group.Define(
		rex.Group.Composite(
			rex.Group.NonCaptured(
				regex.AnyWordChar().Repeat().OneOrMore(),
				rex.Group.NonCaptured(
					rex.Chars.Single('-'), regex.AnyWordChar().Repeat().OneOrMore(),
				).Repeat().ZeroOrMore(),
			),
			regex.AnyNonWordChar().Repeat().OneOrMore(),
		).NonCaptured().Repeat().OneOrMore(),
		rex.Group.Composite(
			regex.AnyNonWordChar().Repeat().OneOrMore(),
			rex.Chars.End(),
		).NonCaptured(),
	),
}

var titleRegex = rex.New(
	rex.Chars.Begin(),
	rex.Group.NonCaptured(titleTokens...),
).MustCompile()

var yearTokens = []dialect.Token{
	rex.Group.NonCaptured(rex.Common.NotClass(rex.Chars.WordCharacter()).Repeat().ZeroOrMore()),
	rex.Group.Define(
		rex.Group.Composite(
			rex.Common.Text("18"), rex.Common.Text("19"), rex.Common.Text("20"),
		).NonCaptured(),
		rex.Chars.Digits().Repeat().Exactly(2),
	),
	rex.Group.Composite(
		rex.Common.NotClass(rex.Chars.WordCharacter()),
		rex.Chars.End(),
	).NonCaptured(),
}

var titleYearRegex = rex.New(
	rex.Chars.Begin(),
	rex.Group.NonCaptured(rex.Group.NonCaptured(titleTokens...), rex.Group.NonCaptured(yearTokens...)),
).MustCompile()

var titleEpisodesRegex = rex.New(
	rex.Chars.Begin(),
	rex.Group.NonCaptured(
		rex.Group.NonCaptured(titleTokens...),
		model.EpisodesToken,
	),
).MustCompile()

var multiRegex = keywords.MustNewRegexFromKeywords("multi", "dual")

var separatorToken = rex.Chars.Runes(" ._")

var titlePartRegex = rex.New(
	separatorToken.Repeat().ZeroOrOne(),
	rex.Group.Define(regex.WordToken()),
	separatorToken.Repeat().ZeroOrOne(),
).MustCompile()

var trimTitleRegex = rex.New(
	rex.Chars.Begin(),
	rex.Group.Composite(
		rex.Group.NonCaptured(
			rex.Chars.Single('['),
			rex.Common.NotClass(rex.Chars.Single(']')).Repeat().OneOrMore(),
			rex.Chars.Single(']'),
		),
		rex.Group.NonCaptured(
			rex.Chars.Single('【'),
			rex.Common.NotClass(rex.Chars.Single('】')).Repeat().OneOrMore(),
			rex.Chars.Single('】'),
		),
	).NonCaptured().Repeat().ZeroOrOne(),
	regex.AnyNonWordChar().Repeat().ZeroOrMore(),
	rex.Group.Define(
		regex.WordToken(),
		rex.Group.NonCaptured(
			rex.Chars.Any(),
			regex.WordToken(),
		).Repeat().ZeroOrMore(),
	),
	regex.AnyNonWordChar().Repeat().ZeroOrMore(),
	rex.Chars.End(),
).MustCompile()

var (
	leadingBracketTagsRegex = regexp.MustCompile(`^(?:\s*(?:\[[^\]]+\]|【[^】]+】))+`)
	animeDashEpisodeRegex   = regexp.MustCompile(
		`(?i)\s+-\s+(\d{1,4})(v\d+)?(?:\s*(?:-|~)\s*(\d{1,4})(?:v\d+)?)?(?:$|([\s(\[.【]))`,
	)
	immediateParenYearRegex = regexp.MustCompile(`^\s*\((?:19|20)\d{2}\)`)
	animeVideoMetaRegex     = regexp.MustCompile(
		`(?i)(?:^|[^a-z0-9])(?:480p|720p|1080p|1440p|2160p|4k|uhd|hevc|x264|x265|` +
			`h\.?264|h\.?265|av1|web-?dl|webrip|bdrip|bluray|10bit|aac|flac)(?:[^a-z0-9]|$)|` +
			`\[[^\]]+\]|【[^】]+】`,
	)
)

const (
	maxAnimeEpisodeNumber = 2000
	maxAnimeEpisodeSpan   = 500
)

func stripLeadingTags(input string) (tags string, remainder string) {
	loc := leadingBracketTagsRegex.FindStringIndex(input)
	if loc == nil {
		return "", input
	}

	tags = strings.TrimSpace(input[:loc[1]])

	remainder = strings.TrimLeft(input[loc[1]:], " ._-\t")
	if strings.TrimSpace(remainder) == "" {
		return "", input
	}

	return tags, remainder
}

func parseRawTitleAndYear(rawTitle string) (string, model.Year) {
	if title, year, _, err := parseTitleYear(rawTitle); err == nil {
		return title, year
	}

	return cleanTitle(rawTitle), 0
}

func cleanTitle(title string) string {
	_, title = stripLeadingTags(title)
	title = titlePartRegex.ReplaceAllStringFunc(title, func(s string) string {
		partMatch := titlePartRegex.FindStringSubmatch(s)
		if partMatch == nil {
			return ""
		}

		return partMatch[1] + " "
	})
	title = trimTitleRegex.ReplaceAllString(title, "$1")

	return title
}

func parseTitleYear(input string) (string, model.Year, string, error) {
	if match := titleYearRegex.FindStringSubmatch(input); match != nil {
		yearMatch, _ := strconv.ParseUint(match[2], 10, 16)
		title := cleanTitle(match[1])

		if title != "" {
			return title, model.Year(yearMatch), input[len(match[0]):], nil
		}
	}

	return "", 0, "", classification.ErrUnmatched
}

func parseTitle(input string) (title string, rest string, err error) {
	if match := titleRegex.FindStringSubmatch(input); match != nil {
		title = cleanTitle(match[1])
		if title != "" {
			return title, input[len(match[0]):], nil
		}
	}

	return "", "", classification.ErrUnmatched
}

func parseTitleYearEpisodes(input string) (string, model.Year, model.Episodes, string, error) {
	if match := titleEpisodesRegex.FindStringSubmatch(input); match != nil {
		title := match[1]
		year := model.Year(0)

		if t, y, _, err := parseTitleYear(title); err == nil {
			title = t
			year = y
		} else {
			title = cleanTitle(title)
		}

		episodes := model.EpisodesMatchToEpisodes(match[2:])

		return title, year, episodes, input[len(match[0]):], nil
	}

	return "", 0, nil, "", classification.ErrUnmatched
}

func parseTitleCJKEpisode(input string) (string, model.Year, model.Episodes, string, error) {
	loc := model.CJKEpisodesFindRegex.FindStringSubmatchIndex(input)
	if loc == nil {
		return "", 0, nil, "", classification.ErrUnmatched
	}

	rawTitle := strings.TrimSpace(input[:loc[0]])
	if rawTitle == "" {
		return "", 0, nil, "", classification.ErrUnmatched
	}

	match := model.CJKEpisodesFindRegex.FindStringSubmatch(input[loc[0]:loc[1]])

	episodes := model.CJKEpisodesMatchToEpisodes(match)
	if len(episodes) == 0 {
		return "", 0, nil, "", classification.ErrUnmatched
	}

	title, year := parseRawTitleAndYear(rawTitle)

	if title == "" {
		return "", 0, nil, "", classification.ErrUnmatched
	}

	return title, year, episodes, input[loc[1]:], nil
}

func parseTitleAnimeEpisode(input string) (string, model.Year, model.Episodes, string, error) {
	matches := animeDashEpisodeRegex.FindAllStringSubmatchIndex(input, -1)
	if len(matches) == 0 {
		return "", 0, nil, "", classification.ErrUnmatched
	}

	hasLeadingTag, _ := stripLeadingTags(input)

	for i := len(matches) - 1; i >= 0; i-- {
		idx := matches[i]
		rawTitle := strings.TrimSpace(input[:idx[0]])

		if rawTitle == "" {
			continue
		}

		rest := input[idx[1]:]
		if idx[8] != -1 {
			rest = input[idx[8]:]
		}

		epStart, err := strconv.Atoi(input[idx[2]:idx[3]])

		if err != nil || epStart < 1 || epStart > maxAnimeEpisodeNumber {
			continue
		}

		hasVersionSuffix := idx[4] != -1
		if epStart >= 1900 && epStart <= 2099 && !hasVersionSuffix {
			continue
		}

		epEnd := epStart

		if idx[6] != -1 {
			parsedEnd, endErr := strconv.Atoi(input[idx[6]:idx[7]])
			if endErr != nil || parsedEnd < epStart || parsedEnd > maxAnimeEpisodeNumber ||
				parsedEnd-epStart > maxAnimeEpisodeSpan ||
				(parsedEnd >= 1900 && parsedEnd <= 2099) {
				continue
			}

			epEnd = parsedEnd
		}

		if hasLeadingTag == "" && immediateParenYearRegex.MatchString(rest) {
			continue
		}

		if hasLeadingTag == "" && !hasVersionSuffix && !animeVideoMetaRegex.MatchString(rest) {
			continue
		}

		title, year := parseRawTitleAndYear(rawTitle)

		if title == "" {
			continue
		}

		episodes := model.Episodes{}
		for ep := epStart; ep <= epEnd; ep++ {
			episodes = episodes.AddEpisode(1, ep)
		}

		return title, year, episodes, rest, nil
	}

	return "", 0, nil, "", classification.ErrUnmatched
}

func ParseTitleYearEpisodes(
	contentType model.NullContentType,
	input string,
) (string, model.Year, model.Episodes, string, error) {
	if !contentType.Valid || contentType.ContentType == model.ContentTypeTvShow {
		if title, year, episodes, rest, err := parseTitleYearEpisodes(input); err == nil {
			return title, year, episodes, rest, nil
		}

		if title, year, episodes, rest, err := parseTitleCJKEpisode(input); err == nil {
			return title, year, episodes, rest, nil
		}

		if title, year, episodes, rest, err := parseTitleAnimeEpisode(input); err == nil {
			return title, year, episodes, rest, nil
		}
	}

	if title, year, rest, err := parseTitleYear(input); err == nil {
		return title, year, nil, rest, nil
	}

	if title, rest, err := parseTitle(input); err == nil {
		return title, 0, nil, rest, nil
	}

	return "", 0, nil, "", classification.ErrUnmatched
}

func ParseVideoContent(torrent model.Torrent, result classification.Result) (classification.ContentAttributes, error) {
	title, year, episodes, rest, err := ParseTitleYearEpisodes(result.ContentType, torrent.Name)
	if err != nil {
		if !result.ContentType.Valid {
			return classification.ContentAttributes{}, err
		}

		rest = torrent.Name
	}

	ct := model.NullContentType{}

	switch {
	case result.ContentType.Valid:
		ct = model.NullContentType{Valid: true, ContentType: result.ContentType.ContentType}
	case len(episodes) > 0 || result.Date.IsValid():
		ct = model.NullContentType{Valid: true, ContentType: model.ContentTypeTvShow}
	case !year.IsNil():
		ct = model.NullContentType{Valid: true, ContentType: model.ContentTypeMovie}
	}

	if ct.ContentType != model.ContentTypeTvShow {
		episodes = nil

		if year.IsNil() {
			title = ""
			rest = torrent.Name
		}
	}

	leadingTags, _ := stripLeadingTags(torrent.Name)

	languages := make(model.Languages)
	for lang := range model.InferLanguages(rest) {
		languages[lang] = struct{}{}
	}

	for lang := range model.InferLanguages(leadingTags) {
		languages[lang] = struct{}{}
	}

	for lang := range model.InferLanguagesFromFiles(torrent.Files) {
		languages[lang] = struct{}{}
	}

	if len(languages) == 0 {
		languages = nil
	}

	attrs := classification.ContentAttributes{
		ContentType: ct,
		BaseTitle:   model.NullString{Valid: title != "", String: title},
		Date:        model.Date{Year: year},
		Episodes:    episodes,
		Languages:   languages,
		LanguageMulti: multiRegex.MatchString(rest) || multiRegex.MatchString(leadingTags) ||
			len(languages) > 1,
	}
	attrs.InferVideoAttributes(rest)

	return attrs, nil
}
