package torznab

import "strings"

type Profile struct {
	ID                      string `validate:"required"`
	Title                   string
	DisableOrderByRelevance bool
	PacksFirst              bool
	DefaultLimit            uint
	MaxLimit                uint
	Tags                    []string
	RequiredTags            []string
	ExcludedTags            []string
	MinSeeders              *uint
	FallbackTitleSearch     bool
	IncludeTags             bool
}

var ProfileDefault = Profile{
	ID:           "default",
	Title:        "bitmagnet",
	PacksFirst:   true,
	DefaultLimit: 100,
	MaxLimit:     100,
}

func (p Profile) MergeDefaults() Profile {
	if p.Title == "" {
		p.Title = ProfileDefault.Title
	}

	if p.DefaultLimit == 0 {
		p.DefaultLimit = ProfileDefault.DefaultLimit
	}

	if p.MaxLimit == 0 {
		p.MaxLimit = ProfileDefault.MaxLimit
	}

	if p.DefaultLimit > p.MaxLimit {
		p.DefaultLimit = p.MaxLimit
	}

	return p
}

const capAvailableYes = "yes"

func (p Profile) Caps() Caps {
	return Caps{
		Server: CapsServer{
			Title: p.Title,
		},
		Limits: CapsLimits{
			Max:     p.MaxLimit,
			Default: p.DefaultLimit,
		},
		Searching: CapsSearching{
			Search: CapsSearch{
				Available: capAvailableYes,
				SupportedParams: strings.Join([]string{
					ParamQuery,
					ParamIMDBID,
					ParamTMDBID,
					ParamTVDBID,
				}, ","),
			},
			TvSearch: CapsSearch{
				Available: capAvailableYes,
				SupportedParams: strings.Join([]string{
					ParamQuery,
					ParamIMDBID,
					ParamTMDBID,
					ParamTVDBID,
					ParamSeason,
					ParamEpisode,
				}, ","),
			},
			MovieSearch: CapsSearch{
				Available: capAvailableYes,
				SupportedParams: strings.Join([]string{
					ParamQuery,
					ParamIMDBID,
					ParamTMDBID,
				}, ","),
			},
			MusicSearch: CapsSearch{
				Available:       capAvailableYes,
				SupportedParams: ParamQuery,
			},
			AudioSearch: CapsSearch{
				Available: "no",
			},
			BookSearch: CapsSearch{
				Available:       capAvailableYes,
				SupportedParams: ParamQuery,
			},
		},
		Categories: CapsCategories{
			Categories: TopLevelCategories,
		},
	}
}
