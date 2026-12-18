package search

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"gorm.io/gen/field"
)

// TorrentContentUnlinkedCriteria matches torrent_contents rows that have no linked content record.
func TorrentContentUnlinkedCriteria() query.Criteria {
	return query.DaoCriteria{
		Conditions: func(ctx query.DBContext) ([]field.Expr, error) {
			return []field.Expr{
				ctx.Query().TorrentContent.ContentID.IsNull(),
			}, nil
		},
		Joins: maps.NewInsertMap(
			maps.MapEntry[string, struct{}]{Key: model.TableNameTorrentContent},
		),
	}
}

// TorrentContentTypeOrUnknownCriteria matches torrent_contents rows with any given type or NULL (unknown).
func TorrentContentTypeOrUnknownCriteria(types ...model.ContentType) query.Criteria {
	if len(types) == 0 {
		return query.AndCriteria{}
	}

	strTypes := make([]string, 0, len(types))
	for _, contentType := range types {
		strTypes = append(strTypes, contentType.String())
	}

	joins := maps.NewInsertMap(
		maps.MapEntry[string, struct{}]{Key: model.TableNameTorrentContent},
	)

	return query.GenCriteria(func(ctx query.DBContext) (query.Criteria, error) {
		q := ctx.Query()

		return query.OrCriteria{
			Criteria: []query.Criteria{
				query.DaoCriteria{
					Conditions: func(query.DBContext) ([]field.Expr, error) {
						return []field.Expr{q.TorrentContent.ContentType.In(strTypes...)}, nil
					},
					Joins: joins,
				},
				query.DaoCriteria{
					Conditions: func(query.DBContext) ([]field.Expr, error) {
						return []field.Expr{q.TorrentContent.ContentType.IsNull()}, nil
					},
					Joins: joins,
				},
			},
		}, nil
	})
}
