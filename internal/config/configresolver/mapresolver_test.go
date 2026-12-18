package configresolver

import (
	"reflect"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapResolver_ResolveSliceWithDuration(t *testing.T) {
	t.Parallel()

	type itemConfig struct {
		Name    string
		Timeout time.Duration
		Wait    time.Duration
	}

	rawMap := map[string]any{
		"providers": []any{
			map[string]any{
				"name":    "armiger",
				"timeout": "5s",
				"wait":    "100ms",
			},
		},
	}

	r := NewMap(rawMap, validator.New())
	resolved, ok, err := r.Resolve([]string{"providers"}, reflect.TypeFor[[]itemConfig]())
	require.NoError(t, err)
	require.True(t, ok)

	items, ok := resolved.([]any)
	require.True(t, ok)
	require.Len(t, items, 1)

	item, ok := items[0].(itemConfig)
	require.True(t, ok)
	assert.Equal(t, "armiger", item.Name)
	assert.Equal(t, 5*time.Second, item.Timeout)
	assert.Equal(t, 100*time.Millisecond, item.Wait)
}
