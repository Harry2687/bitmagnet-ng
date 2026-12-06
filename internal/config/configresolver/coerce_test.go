package configresolver

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestCoerceStringValue_FloatAndRateLimit(t *testing.T) {
	t.Parallel()

	val, err := coerceStringValue("200.5", reflect.TypeOf(rate.Limit(0)))
	require.NoError(t, err)
	assert.InDelta(t, 200.5, val.(float64), 0.0001)
}
