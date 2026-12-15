package configfx

import (
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configresolver"
	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

func TestConfig(t *testing.T) {
	t.Parallel()

	type Nested struct {
		NestedKey           string `validate:"uppercase"`
		NestedKeyFromConfig string
		IntWithValidation   int `validate:"min=1,max=10"`
		IntSlice            []int
		DB                  int
	}

	type TestConfig struct {
		Foo         string `validate:"lowercase"`
		Bar         int
		Nested      Nested
		StringSlice []string
		StructSlice []Nested
		Duration    time.Duration
		Duration2   time.Duration
	}

	defaultConfig := TestConfig{
		Foo:         "default",
		Bar:         2,
		StringSlice: []string{"a", "b", "c"},
		Nested: Nested{
			NestedKey: "NESTED",
		},
	}
	fx.New(
		NewConfigModule[TestConfig]("test", defaultConfig),
		fx.Provide(
			fx.Annotated{
				Group: "config_resolvers",
				Target: func() (configresolver.Resolver, error) {
					return configresolver.NewEnv(map[string]string{
						"TEST_DURATION":                   "2s",
						"TEST_NESTED_INT_WITH_VALIDATION": "2",
						"TEST_NESTED_DB":                  "3",
					}, configresolver.WithPriority(-10)), nil
				},
			},
		),
		fx.Provide(
			fx.Annotated{
				Group: "config_resolvers",
				Target: func(val *validator.Validate) (configresolver.Resolver, error) {
					return configresolver.NewFromYamlFile("./test_config.yaml", false, val)
				},
			},
		),
		fx.Provide(
			fx.Annotated{
				Group: "config_resolvers",
				Target: func(val *validator.Validate) (configresolver.Resolver, error) {
					return configresolver.NewFromYamlFile("./missing.yaml", true, val)
				},
			},
		),
		fx.Provide(validator.New),
		fx.Provide(config.New),
		fx.Invoke(func(cfg TestConfig, shutdowner fx.Shutdowner) {
			assert.Equal(t, TestConfig{
				Foo:         "foo",
				Bar:         2,
				StringSlice: []string{"a", "b", "c"},
				Duration:    time.Second * 2,
				Duration2:   time.Second * 3,
				Nested: Nested{
					NestedKey:           "NESTED",
					NestedKeyFromConfig: "from_config",
					IntWithValidation:   2,
					IntSlice:            []int{1, 2, 3},
					DB:                  3,
				},
				StructSlice: []Nested{
					{
						NestedKey:         "FOO",
						IntWithValidation: 1,
					},
					{
						NestedKey:         "BAR",
						IntWithValidation: 2,
					},
				},
			}, cfg)
			shutdownErr := shutdowner.Shutdown()
			assert.NoError(t, shutdownErr)
		}),
	).Run()
}

func TestConfigAcronymsAndAliases(t *testing.T) {
	t.Parallel()

	const appKey = "app"

	type ClientConfig struct {
		URL string
	}

	type AliasTestConfig struct {
		QBittorrent       ClientConfig `config:"qbittorrent,q_bittorrent"`
		IndexerIDs        []int
		ExcludeIndexerIDs []int `config:"exclude_indexer_ids,exclude_indexer_i_ds"`
	}

	t.Run("resolves canonical keys and reports canonical paths", func(t *testing.T) {
		t.Parallel()

		val := validator.New()
		res, err := config.New(config.Params{
			Specs: []config.Spec{
				{Key: appKey, DefaultValue: AliasTestConfig{}},
			},
			Resolvers: []configresolver.Resolver{
				configresolver.NewEnv(map[string]string{
					"APP_QBITTORRENT_URL":     "http://qbit:8080",
					"APP_INDEXER_IDS":         "1,2,3",
					"APP_EXCLUDE_INDEXER_IDS": "4,5",
				}, configresolver.WithPriority(-10)),
			},
			Validate: val,
		})
		require.NoError(t, err)

		cfg, ok := res.Resolved.NodeMap[appKey].Value.(AliasTestConfig)
		assert.True(t, ok)
		assert.Equal(t, "http://qbit:8080", cfg.QBittorrent.URL)
		assert.Equal(t, []int{1, 2, 3}, cfg.IndexerIDs)
		assert.Equal(t, []int{4, 5}, cfg.ExcludeIndexerIDs)

		appNode := res.Resolved.NodeMap[appKey]
		assert.Equal(t, "app.qbittorrent", appNode.ChildMap["qbittorrent"].PathString)
		assert.Equal(t, "app.qbittorrent.url", appNode.ChildMap["qbittorrent"].ChildMap["url"].PathString)
		assert.Equal(t, "app.indexer_ids", appNode.ChildMap["indexer_ids"].PathString)
		assert.Equal(t, "app.exclude_indexer_ids", appNode.ChildMap["exclude_indexer_ids"].PathString)
	})

	t.Run("falls back to legacy aliases and prefers primary over alias", func(t *testing.T) {
		t.Parallel()

		val := validator.New()
		res, err := config.New(config.Params{
			Specs: []config.Spec{
				{Key: appKey, DefaultValue: AliasTestConfig{}},
			},
			Resolvers: []configresolver.Resolver{
				configresolver.NewEnv(map[string]string{
					"APP_Q_BITTORRENT_URL":     "http://legacy-qbit:8080",
					"APP_INDEXER_I_DS":         "10,20",
					"APP_EXCLUDE_INDEXER_IDS":  "99",
					"APP_EXCLUDE_INDEXER_I_DS": "88",
				}, configresolver.WithPriority(-10)),
			},
			Validate: val,
		})
		require.NoError(t, err)

		cfg, ok := res.Resolved.NodeMap[appKey].Value.(AliasTestConfig)
		assert.True(t, ok)
		assert.Equal(t, "http://legacy-qbit:8080", cfg.QBittorrent.URL)
		assert.Equal(t, []int{10, 20}, cfg.IndexerIDs)
		assert.Equal(t, []int{99}, cfg.ExcludeIndexerIDs)
	})

	t.Run("resolves yaml map with canonical and legacy struct keys", func(t *testing.T) {
		t.Parallel()

		val := validator.New()
		res, err := config.New(config.Params{
			Specs: []config.Spec{
				{Key: appKey, DefaultValue: AliasTestConfig{}},
			},
			Resolvers: []configresolver.Resolver{
				configresolver.NewMap(map[string]any{
					appKey: map[string]any{
						"qbittorrent": map[string]any{
							"url": "http://yaml-qbit:8080",
						},
						"indexer_ids": []any{7, 8},
					},
				}, val),
			},
			Validate: val,
		})
		require.NoError(t, err)

		cfg, ok := res.Resolved.NodeMap[appKey].Value.(AliasTestConfig)
		assert.True(t, ok)
		assert.Equal(t, "http://yaml-qbit:8080", cfg.QBittorrent.URL)
		assert.Equal(t, []int{7, 8}, cfg.IndexerIDs)
	})
}
