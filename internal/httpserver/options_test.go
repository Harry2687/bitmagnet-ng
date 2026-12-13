package httpserver

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubOption struct {
	key string
}

func (o stubOption) Key() string {
	return o.key
}

func (stubOption) Apply(*gin.Engine) error {
	return nil
}

type stubOptInOption struct {
	stubOption
}

func (stubOptInOption) OptIn() bool {
	return true
}

func TestResolveOptions(t *testing.T) {
	t.Parallel()

	const (
		optGraphQL    = "graphql"
		optPrometheus = "prometheus"
		optWebUI      = "webui"
		optPprof      = "pprof"
	)

	all := []Option{
		stubOption{key: optGraphQL},
		stubOption{key: optPrometheus},
		stubOption{key: optWebUI},
		stubOptInOption{stubOption: stubOption{key: optPprof}},
	}

	keys := func(opts []Option) []string {
		out := make([]string, 0, len(opts))
		for _, o := range opts {
			out = append(out, o.Key())
		}

		return out
	}

	t.Run("wildcard excludes opt-in options like pprof by default", func(t *testing.T) {
		t.Parallel()

		resolved, err := resolveOptions([]string{"*"}, all)
		require.NoError(t, err)
		assert.Equal(t, []string{optGraphQL, optPrometheus, optWebUI}, keys(resolved))
	})

	t.Run("explicit pprof enables opt-in option alongside wildcard", func(t *testing.T) {
		t.Parallel()

		resolved, err := resolveOptions([]string{"*", optPprof}, all)
		require.NoError(t, err)
		assert.Equal(t, []string{optGraphQL, optPprof, optPrometheus, optWebUI}, keys(resolved))
	})

	t.Run("explicit negation excludes specific options", func(t *testing.T) {
		t.Parallel()

		resolved, err := resolveOptions([]string{"*", "-" + optPrometheus}, all)
		require.NoError(t, err)
		assert.Equal(t, []string{optGraphQL, optWebUI}, keys(resolved))
	})

	t.Run("unknown option or unknown exclusion returns error", func(t *testing.T) {
		t.Parallel()

		_, err := resolveOptions([]string{"*", "bogus"}, all)
		require.Error(t, err)

		_, err = resolveOptions([]string{"*", "-bogus"}, all)
		require.Error(t, err)
	})
}
