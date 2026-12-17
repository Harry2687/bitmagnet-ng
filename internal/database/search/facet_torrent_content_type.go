package search

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"gorm.io/gen/field"
)

const TorrentContentTypeFacetKey = "content_type"

func TorrentContentTypeFacet(options ...query.FacetOption) query.Facet {
	return torrentContentTypeFacet{
		torrentContentAttributeFacet[model.ContentType]{
			FacetConfig: query.NewFacetConfig(
				append([]query.FacetOption{
					query.FacetHasKey(TorrentContentTypeFacetKey),
					query.FacetHasLabel("Content Type"),
					query.FacetUsesOrLogic(),
				}, options...)...,
			),
			field: func(q *dao.Query) field.Field {
				return field.NewField(
					q.TorrentContent.TableName(),
					string(q.TorrentContent.ContentType.ColumnName()),
				)
			},
			parse: model.ParseContentType,
		},
	}
}

type torrentContentTypeFacet struct {
	torrentContentAttributeFacet[model.ContentType]
}

func (torrentContentTypeFacet) Values(query.FacetContext) (map[string]string, error) {
	values := make(map[string]string)
	values["null"] = "Unknown"

	for _, contentType := range model.ContentTypeValues() {
		values[string(contentType)] = contentType.Label()
	}

	return values, nil
}
