package httpserver

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/stretchr/testify/assert"
)

func TestPprofOptionIsOptIn(t *testing.T) {
	t.Parallel()

	var opt httpserver.Option = pprofBuilder{}

	optIn, ok := opt.(httpserver.OptInOption)
	assert.True(t, ok)
	assert.True(t, optIn.OptIn())
}
