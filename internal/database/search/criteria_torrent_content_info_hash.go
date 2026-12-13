package search

import (
	"github.com/Harry2687/bitmagnet-ng/internal/database/query"
	"github.com/Harry2687/bitmagnet-ng/internal/model"
	"github.com/Harry2687/bitmagnet-ng/internal/protocol"
	"gorm.io/gen/field"
)

func TorrentContentInfoHashCriteria(infoHashes ...protocol.ID) query.Criteria {
	return infoHashCriteria(model.TableNameTorrentContent, infoHashes...)
}

func TorrentContentInfoHashGreaterThanCriteria(minInfoHash protocol.ID) query.Criteria {
	return query.DaoCriteria{
		Conditions: func(ctx query.DBContext) ([]field.Expr, error) {
			return []field.Expr{
				ctx.Query().TorrentContent.InfoHash.Gt(minInfoHash),
			}, nil
		},
	}
}
