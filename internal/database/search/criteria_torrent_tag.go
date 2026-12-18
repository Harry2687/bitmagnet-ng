package search

import (
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"gorm.io/gen"
)

func normalizeTagNames(tagNames ...string) []string {
	out := make([]string, 0, len(tagNames))
	seen := make(map[string]struct{}, len(tagNames))

	for _, raw := range tagNames {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}

		if _, ok := seen[tag]; ok {
			continue
		}

		seen[tag] = struct{}{}

		out = append(out, tag)
	}

	return out
}

func TorrentTagCriteria(tagNames ...string) query.Criteria {
	cleanTags := normalizeTagNames(tagNames...)

	return query.GenCriteria(func(ctx query.DBContext) (query.Criteria, error) {
		q := ctx.Query()

		return query.OrCriteria{
			Criteria: []query.Criteria{
				query.RawCriteria{
					Query: gen.Exists(
						q.TorrentTag.Where(
							q.TorrentTag.InfoHash.EqCol(q.Torrent.InfoHash),
							q.TorrentTag.Name.In(cleanTags...),
						),
					),
					Joins: maps.NewInsertMap(
						maps.MapEntry[string, struct{}]{Key: model.TableNameTorrent},
					),
				},
			},
		}, nil
	})
}

// TorrentRequiredTagsCriteria matches torrents that have every specified tag.
func TorrentRequiredTagsCriteria(tagNames ...string) query.Criteria {
	cleanTags := normalizeTagNames(tagNames...)
	if len(cleanTags) == 0 {
		return query.AndCriteria{}
	}

	criteria := make([]query.Criteria, 0, len(cleanTags))
	for _, tag := range cleanTags {
		criteria = append(criteria, TorrentTagCriteria(tag))
	}

	return query.AndCriteria{Criteria: criteria}
}

// TorrentTagNotCriteria matches torrents that have none of the specified tags.
func TorrentTagNotCriteria(tagNames ...string) query.Criteria {
	cleanTags := normalizeTagNames(tagNames...)
	if len(cleanTags) == 0 {
		return query.AndCriteria{}
	}

	return query.Not(TorrentTagCriteria(cleanTags...))
}
