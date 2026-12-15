package search

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"gorm.io/gen"
)

type contentMap = map[model.ContentType]map[string]map[string]struct{}

func contentMapFromRefs(refs ...model.ContentRef) contentMap {
	m := make(contentMap)
	for _, ref := range refs {
		if _, ok := m[ref.Type]; !ok {
			m[ref.Type] = make(map[string]map[string]struct{})
		}

		if _, ok := m[ref.Type][ref.Source]; !ok {
			m[ref.Type][ref.Source] = make(map[string]struct{})
		}

		m[ref.Type][ref.Source][ref.ID] = struct{}{}
	}

	return m
}

func ContentCanonicalIdentifierCriteria(refs ...model.ContentRef) query.Criteria {
	return contentCanonicalIdentifierCriteria(contentMapFromRefs(refs...))
}

func contentCanonicalIdentifierCriteria(contentMap contentMap) query.Criteria {
	return query.GenCriteria(func(ctx query.DBContext) (query.Criteria, error) {
		q := ctx.Query()
		criteria := make([]query.Criteria, 0, len(contentMap))

		for contentType, sourceMap := range contentMap {
			for source, idMap := range sourceMap {
				conds := make([]gen.Condition, 0, 3)
				if !contentType.IsNil() {
					conds = append(conds, q.Content.Type.Eq(contentType.String()))
				}

				ids := make([]string, 0, len(idMap))
				for id := range idMap {
					ids = append(ids, id)
				}

				conds = append(conds,
					q.Content.Source.Eq(source),
					q.Content.ID.In(ids...),
				)
				criteria = append(criteria, query.RawCriteria{
					Query: q.Content.Where(conds...).UnderlyingDB(),
					Joins: maps.NewInsertMap(
						maps.MapEntry[string, struct{}]{Key: model.TableNameContent},
					),
				})
			}
		}

		return query.Or(criteria...), nil
	})
}

func ContentAlternativeIdentifierCriteria(refs ...model.ContentRef) query.Criteria {
	return contentAlternativeIdentifierCriteria(contentMapFromRefs(refs...))
}

func contentAlternativeIdentifierCriteria(contentMap contentMap) query.Criteria {
	return query.GenCriteria(func(ctx query.DBContext) (query.Criteria, error) {
		q := ctx.Query()
		criteria := make([]query.Criteria, 0, len(contentMap))

		for contentType, sourceMap := range contentMap {
			for source, idMap := range sourceMap {
				conds := make([]gen.Condition, 0, 6)
				if !contentType.IsNil() {
					conds = append(conds, q.ContentAttribute.ContentType.Eq(contentType))
				}

				ids := make([]string, 0, len(idMap))
				for id := range idMap {
					ids = append(ids, id)
				}

				conds = append(conds,
					q.ContentAttribute.ContentType.EqCol(q.Content.Type),
					q.ContentAttribute.ContentSource.EqCol(q.Content.Source),
					q.ContentAttribute.ContentID.EqCol(q.Content.ID),
					q.ContentAttribute.Source.Eq(source),
					q.ContentAttribute.Value.In(ids...),
				)
				criteria = append(criteria, query.RawCriteria{
					Query: gen.Exists(
						q.ContentAttribute.Where(conds...),
					),
					Joins: maps.NewInsertMap(
						maps.MapEntry[string, struct{}]{Key: model.TableNameContent},
					),
				})
			}
		}

		return query.Or(criteria...), nil
	})
}

func ContentIdentifierCriteria(refs ...model.ContentRef) query.Criteria {
	m := contentMapFromRefs(refs...)

	return query.OrCriteria{
		Criteria: []query.Criteria{
			contentCanonicalIdentifierCriteria(m),
			contentAlternativeIdentifierCriteria(m),
		},
	}
}

// TorrentContentCanonicalIdentifierCriteria filters torrent_contents directly without joining content.
func TorrentContentCanonicalIdentifierCriteria(refs ...model.ContentRef) query.Criteria {
	return torrentContentCanonicalIdentifierCriteria(contentMapFromRefs(refs...))
}

func torrentContentCanonicalIdentifierCriteria(contentMap contentMap) query.Criteria {
	return query.GenCriteria(func(ctx query.DBContext) (query.Criteria, error) {
		q := ctx.Query()
		criteria := make([]query.Criteria, 0, len(contentMap))

		for contentType, sourceMap := range contentMap {
			for source, idMap := range sourceMap {
				conds := make([]gen.Condition, 0, 3)
				if !contentType.IsNil() {
					conds = append(conds, q.TorrentContent.ContentType.Eq(contentType.String()))
				}

				ids := make([]string, 0, len(idMap))
				for id := range idMap {
					ids = append(ids, id)
				}

				conds = append(conds,
					q.TorrentContent.ContentSource.Eq(source),
					q.TorrentContent.ContentID.In(ids...),
				)
				criteria = append(criteria, query.RawCriteria{
					Query: q.TorrentContent.Where(conds...).UnderlyingDB(),
				})
			}
		}

		return query.Or(criteria...), nil
	})
}

// TorrentContentAlternativeIdentifierCriteria filters torrent_contents via a content_attributes semi-join
// without joining the content table.
func TorrentContentAlternativeIdentifierCriteria(refs ...model.ContentRef) query.Criteria {
	return torrentContentAlternativeIdentifierCriteria(contentMapFromRefs(refs...))
}

func torrentContentAlternativeIdentifierCriteria(contentMap contentMap) query.Criteria {
	return query.GenCriteria(func(query.DBContext) (query.Criteria, error) {
		criteria := make([]query.Criteria, 0, len(contentMap))

		for contentType, sourceMap := range contentMap {
			for source, idMap := range sourceMap {
				ids := make([]string, 0, len(idMap))
				for id := range idMap {
					ids = append(ids, id)
				}

				if !contentType.IsNil() {
					criteria = append(criteria, query.DBCriteria{
						SQL: "(torrent_contents.content_type, torrent_contents.content_source, " +
							"torrent_contents.content_id) IN " +
							"(SELECT content_type, content_source, content_id FROM content_attributes " +
							"WHERE source = ? AND value IN ? AND content_type = ?)",
						Args: []any{source, ids, contentType.String()},
					})
				} else {
					criteria = append(criteria, query.DBCriteria{
						SQL: "(torrent_contents.content_type, torrent_contents.content_source, " +
							"torrent_contents.content_id) IN " +
							"(SELECT content_type, content_source, content_id FROM content_attributes " +
							"WHERE source = ? AND value IN ?)",
						Args: []any{source, ids},
					})
				}
			}
		}

		return query.Or(criteria...), nil
	})
}
