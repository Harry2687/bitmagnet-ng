package search

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"
)

const QueueJobQueueFacetKey = "queue"

func QueueJobQueueFacet(options ...query.FacetOption) query.Facet {
	return queueJobQueueFacet{
		FacetConfig: query.NewFacetConfig(
			append([]query.FacetOption{
				query.FacetHasKey(QueueJobQueueFacetKey),
				query.FacetHasLabel("Queue"),
				query.FacetUsesOrLogic(),
			}, options...)...,
		),
	}
}

type queueJobQueueFacet struct {
	query.FacetConfig
}

func (queueJobQueueFacet) Values(ctx query.FacetContext) (map[string]string, error) {
	q := ctx.Query().QueueJob
	var queueNames []string
	err := q.WithContext(ctx.Context()).Distinct(q.Queue).Pluck(q.Queue, &queueNames)
	if err != nil {
		return nil, err
	}

	values := make(map[string]string, len(queueNames))
	for _, name := range queueNames {
		if name != "" {
			values[name] = name
		}
	}

	return values, nil
}

func (queueJobQueueFacet) Criteria(filter query.FacetFilter) []query.Criteria {
	values := filter.Values()
	if len(values) == 0 {
		return nil
	}

	return []query.Criteria{
		QueueJobQueueCriteria(filter.Values()...),
	}
}
