package search

import (
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"gorm.io/gen/field"
)

func TorrentContentSizeRangeCriteria(minBytes, maxBytes *uint) query.Criteria {
	return query.DaoCriteria{
		Conditions: func(ctx query.DBContext) ([]field.Expr, error) {
			return uintRangeConditions(ctx.Query().TorrentContent.Size, minBytes, maxBytes), nil
		},
	}
}

func TorrentContentSeedersRangeCriteria(minSeeders, maxSeeders *uint) query.Criteria {
	return query.DaoCriteria{
		Conditions: func(_ query.DBContext) ([]field.Expr, error) {
			seedersField := field.NewUint(model.TableNameTorrentContent, "seeders")
			return uintRangeConditions(seedersField, minSeeders, maxSeeders), nil
		},
	}
}

func TorrentContentPublishedAtRangeCriteria(from, to *time.Time) query.Criteria {
	return query.DaoCriteria{
		Conditions: func(ctx query.DBContext) ([]field.Expr, error) {
			return timeRangeConditions(ctx.Query().TorrentContent.PublishedAt, from, to), nil
		},
	}
}

func uintRangeConditions(target field.Uint, minVal, maxVal *uint) []field.Expr {
	conditions := make([]field.Expr, 0, 2)

	if minVal != nil {
		conditions = append(conditions, target.Gte(*minVal))
	}

	if maxVal != nil {
		conditions = append(conditions, target.Lte(*maxVal))
	}

	return conditions
}

func timeRangeConditions(target field.Time, from, to *time.Time) []field.Expr {
	conditions := make([]field.Expr, 0, 2)

	if from != nil {
		conditions = append(conditions, target.Gte(*from))
	}

	if to != nil {
		conditions = append(conditions, target.Lte(*to))
	}

	return conditions
}
