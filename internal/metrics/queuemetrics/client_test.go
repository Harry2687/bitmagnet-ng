package queuemetrics

import (
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/metrics"
	"github.com/stretchr/testify/assert"
)

func TestQueueMetricsParenthesizesORConditions(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)

	sqlStr, params := buildQuery(Request{
		BucketDuration: metrics.BucketDuration("hour"),
		StartTime:      start,
		EndTime:        end,
	})

	assert.Contains(
		t,
		sqlStr,
		"WHERE ((status != 'pending' OR created_at >= ?) AND (status = 'pending' OR ran_at >= ?) "+
			"AND (status != 'pending' OR created_at <= ?) AND (status = 'pending' OR ran_at <= ?))",
	)
	assert.Len(t, params, 6)
}
