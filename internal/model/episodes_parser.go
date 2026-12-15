package model

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/keywords"
	"github.com/hedhyw/rex/pkg/dialect"
	"github.com/hedhyw/rex/pkg/rex"
)

const maxEpisodeRangeSpan = 500

func rangeTokenDigits(runes string, minDigits, maxDigits int) dialect.Token {
	return rex.Group.Define(
		rex.Group.Define(rex.Chars.Digits().Repeat().Between(minDigits, maxDigits)),
		rex.Group.Composite(
			rex.Group.Define(
				rex.Chars.Whitespace().Repeat().ZeroOrOne(),
				rex.Chars.Single('-'),
				rex.Chars.Whitespace().Repeat().ZeroOrOne(),
				rex.Group.NonCaptured(
					rex.Chars.Runes(runes).Repeat().ZeroOrOne(),
					rex.Chars.Whitespace().Repeat().ZeroOrOne(),
				).Repeat().ZeroOrOne(),
				rex.Group.Define(rex.Chars.Digits().Repeat().Between(minDigits, maxDigits)),
			).NonCaptured(),
			rex.Group.Define(
				rex.Chars.Whitespace().Repeat().ZeroOrOne(),
				rex.Chars.Single(','),
				rex.Chars.Whitespace().Repeat().ZeroOrOne(),
				rex.Group.NonCaptured(
					rex.Chars.Runes(runes).Repeat().ZeroOrOne(),
					rex.Chars.Whitespace().Repeat().ZeroOrOne(),
				).Repeat().ZeroOrOne(),
				rex.Group.Define(rex.Chars.Digits().Repeat().Between(minDigits, maxDigits)),
				rex.Chars.Whitespace().Repeat().ZeroOrOne(),
			).NonCaptured().Repeat().OneOrMore(),
		).NonCaptured().Repeat().ZeroOrOne(),
	)
}

var seasonToken = rex.Group.Define(
	rex.Group.Composite(
		rex.Group.NonCaptured(
			rex.Group.Composite(
				keywords.MustNewRexTokensFromKeywords(
					"season",
					"temporada",
					"temp",
					"staffel",
					"saison",
					"stagione",
					"sezon",
					"сезон",
				)...,
			).NonCaptured(),
			rex.Chars.Runes(" ._").Repeat().ZeroOrOne(),
		),
		rex.Group.NonCaptured(
			rex.Chars.Runes("sS"),
			rex.Chars.Whitespace().Repeat().ZeroOrOne(),
		),
	).NonCaptured(),
	rangeTokenDigits("sS", 1, 2),
	rex.Chars.Runes(" ._").Repeat().ZeroOrOne(),
).NonCaptured()

var episodeToken = rex.Group.Define(
	rex.Group.Composite(
		keywords.MustNewRexTokensFromKeywords(
			"episode",
			"ep",
			"e",
			"episodio",
			"folge",
			"épisode",
			"cap",
			"capitulo",
			"capítulo",
			"серия",
		)...,
	).NonCaptured(),
	rex.Chars.Runes(" ._").Repeat().ZeroOrOne(),
	rangeTokenDigits("eE", 1, 4),
).NonCaptured()

var episodesRegularTokens = rex.Group.Define(
	seasonToken,
	episodeToken.Repeat().ZeroOrOne(),
).NonCaptured()

var episodesXFormatTokens = rex.Group.Define(
	rex.Group.Define(
		rex.Group.Define(rex.Chars.Digits().Repeat().Between(1, 2)),
		rex.Chars.Runes("xX"),
		rex.Group.Define(rex.Chars.Digits().Repeat().Between(1, 4)),
	).NonCaptured(),
	rex.Group.Define(
		rex.Chars.Whitespace().Repeat().ZeroOrOne(),
		rex.Chars.Single('-'),
		rex.Chars.Whitespace().Repeat().ZeroOrOne(),
		rex.Group.Define(rex.Chars.Digits().Repeat().Between(1, 4)),
	).NonCaptured().Repeat().ZeroOrOne(),
).NonCaptured()

var EpisodesToken = rex.Group.Composite(
	episodesRegularTokens,
	episodesXFormatTokens,
)

var episodesRegex = rex.New(
	rex.Chars.Begin(),
	EpisodesToken,
	rex.Chars.End(),
).MustCompile()

var (
	cjkEpisodesPattern = `第(\d{1,2})季(?:[\s._-]*第(\d{1,4})(?:[-~](\d{1,4}))?[集話话回])?|` + //nolint:gosmopolitan
		`第(\d{1,4})(?:[-~](\d{1,4}))?[集話话回]` //nolint:gosmopolitan
	cjkEpisodesRegex     = regexp.MustCompile(`^` + cjkEpisodesPattern + `$`)
	CJKEpisodesFindRegex = regexp.MustCompile(cjkEpisodesPattern)
)

func EpisodesMatchToEpisodes(match []string) Episodes {
	if len(match) < 12 {
		return nil
	}

	episodes := Episodes{}

	if match[1] != "" {
		// regular format
		seasonStart, _ := strconv.ParseInt(match[2], 10, 16)

		if match[5] == "" {
			// no episodes
			switch {
			case match[3] != "":
				// a season range
				seasonEnd, _ := strconv.ParseInt(match[3], 10, 16)
				if seasonEnd >= seasonStart && seasonEnd-seasonStart <= maxEpisodeRangeSpan {
					for i := seasonStart; i <= seasonEnd; i++ {
						episodes = episodes.AddSeason(int(i))
					}
				} else {
					episodes = episodes.AddSeason(int(seasonStart))
				}
			case match[4] != "":
				// a list of seasons
				includedSeasons := strings.Split(match[1], ",")
				for _, season := range includedSeasons {
					seasonIndex, _ := strconv.ParseInt(season, 10, 16)
					episodes = episodes.AddSeason(int(seasonIndex))
				}
			default:
				// or just a single season
				episodes = episodes.AddSeason(int(seasonStart))
			}
		} else {
			// episodes
			episodeStart, _ := strconv.ParseInt(match[6], 10, 16)

			switch {
			case match[7] != "":
				// an episode range
				episodeEnd, _ := strconv.ParseInt(match[7], 10, 16)
				if episodeEnd >= episodeStart && episodeEnd-episodeStart <= maxEpisodeRangeSpan {
					for i := episodeStart; i <= episodeEnd; i++ {
						episodes = episodes.AddEpisode(int(seasonStart), int(i))
					}
				} else {
					episodes = episodes.AddEpisode(int(seasonStart), int(episodeStart))
				}
			case match[8] != "":
				// a list of episodes
				includedEpisodes := strings.Split(match[5], ",")
				for _, episode := range includedEpisodes {
					episodeIndex, _ := strconv.ParseInt(episode, 10, 16)
					episodes = episodes.AddEpisode(int(seasonStart), int(episodeIndex))
				}
			default:
				// a single episode
				episodes = episodes.AddEpisode(int(seasonStart), int(episodeStart))
			}
		}
	} else {
		// x format
		season, _ := strconv.ParseInt(match[9], 10, 16)
		episodeStart, _ := strconv.ParseInt(match[10], 10, 16)
		episodeEnd := episodeStart

		if match[11] != "" {
			parsedEnd, _ := strconv.ParseInt(match[11], 10, 16)
			if parsedEnd >= episodeStart && parsedEnd-episodeStart <= maxEpisodeRangeSpan {
				episodeEnd = parsedEnd
			}
		}

		for i := episodeStart; i <= episodeEnd; i++ {
			episodes = episodes.AddEpisode(int(season), int(i))
		}
	}

	return episodes
}

func CJKEpisodesMatchToEpisodes(match []string) Episodes {
	if len(match) < 6 {
		return nil
	}

	episodes := Episodes{}

	if match[1] != "" {
		season, _ := strconv.Atoi(match[1])
		if match[2] == "" {
			return episodes.AddSeason(season)
		}

		epStart, _ := strconv.Atoi(match[2])
		epEnd := epStart

		if match[3] != "" {
			if parsedEnd, err := strconv.Atoi(match[3]); err == nil &&
				parsedEnd >= epStart && parsedEnd-epStart <= maxEpisodeRangeSpan {
				epEnd = parsedEnd
			}
		}

		for ep := epStart; ep <= epEnd; ep++ {
			episodes = episodes.AddEpisode(season, ep)
		}

		return episodes
	}

	if match[4] != "" {
		epStart, _ := strconv.Atoi(match[4])
		epEnd := epStart

		if match[5] != "" {
			if parsedEnd, err := strconv.Atoi(match[5]); err == nil &&
				parsedEnd >= epStart && parsedEnd-epStart <= maxEpisodeRangeSpan {
				epEnd = parsedEnd
			}
		}

		for ep := epStart; ep <= epEnd; ep++ {
			episodes = episodes.AddEpisode(1, ep)
		}

		return episodes
	}

	return nil
}

func ParseEpisodes(input string) Episodes {
	if match := episodesRegex.FindStringSubmatch(input); len(match) > 1 {
		return EpisodesMatchToEpisodes(match[1:])
	}

	if match := cjkEpisodesRegex.FindStringSubmatch(strings.TrimSpace(input)); match != nil {
		return CJKEpisodesMatchToEpisodes(match)
	}

	return nil
}
