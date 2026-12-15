package configcmd

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"
	"go.uber.org/zap"
)

func TestConfigShowCommand(t *testing.T) {
	t.Parallel()

	resolved := config.ResolvedConfig{
		NodeMap: map[string]config.ResolvedNode{
			"http_server": {
				PathString: "http_server",
				Type:       reflect.TypeFor[struct{}](),
				IsStruct:   true,
				ChildMap: map[string]config.ResolvedNode{
					"local_address": {
						PathString:   "http_server.local_address",
						Type:         reflect.TypeFor[string](),
						ValueLabel:   ":3333",
						DefaultLabel: ":3333",
						ResolverKey:  "",
					},
					"base_path": {
						PathString:   "http_server.base_path",
						Type:         reflect.TypeFor[string](),
						ValueLabel:   "/bitmagnet",
						DefaultLabel: "",
						ResolverKey:  "env",
					},
				},
			},
		},
	}

	res, err := New(Params{
		Config: resolved,
		Logger: zap.NewNop().Sugar(),
	})
	require.NoError(t, err)

	var out bytes.Buffer
	app := &cli.App{
		Writer:   &out,
		Commands: []*cli.Command{res.Command},
	}

	require.NoError(t, app.RunContext(t.Context(), []string{"bitmagnet", "config", "show"}))

	rendered := out.String()
	assert.Contains(t, rendered, "http_server.local_address")
	assert.Contains(t, rendered, "default")
	assert.Contains(t, rendered, "http_server.base_path")
	assert.Contains(t, rendered, "/bitmagnet")
	assert.Contains(t, rendered, "env")
}
