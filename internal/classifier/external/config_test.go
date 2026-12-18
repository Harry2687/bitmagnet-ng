package external

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_ResolvedProviders(t *testing.T) {
	t.Parallel()

	t.Run("top-level env-style config resolves single default provider", func(t *testing.T) {
		t.Parallel()

		cfg := NewDefaultConfig()
		cfg.Enabled = true
		cfg.Protocol = ProtocolArmiger
		cfg.URL = "http://armiger-ultra:8096"
		cfg.AllowPrePersist = true

		assert.True(t, cfg.HasEnabledProviders())

		providers, err := cfg.ResolvedProviders()
		require.NoError(t, err)
		require.Len(t, providers, 1)
		assert.Equal(t, "default", providers[0].Name)
		assert.Equal(t, ProtocolArmiger, providers[0].Protocol)
		assert.Equal(t, "http://armiger-ultra:8096/v1/bitmagnet/classify", providers[0].URL)
		assert.True(t, providers[0].AllowPrePersist)
		assert.True(t, providers[0].OverwriteContentType)
		assert.False(t, providers[0].OverwriteBaseTitle)
	})

	t.Run("multi-provider config inherits defaults and skips disabled", func(t *testing.T) {
		t.Parallel()

		allowPrivateFalse := false
		minConf := 0.85
		overwriteTitle := true

		cfg := NewDefaultConfig()
		cfg.Timeout = 4 * time.Second
		cfg.APIKey = "global-key"
		cfg.Headers = map[string]string{"X-Global": "1", "X-Override": "base"}
		cfg.DeleteTags = []string{" Armiger-Mondrian-Failed ", "armiger-junk", "armiger-junk"}
		cfg.Providers = []ProviderConfig{
			{
				Name:     "Armiger",
				Protocol: ProtocolArmiger,
				URL:      "http://armiger:8096/v1/bitmagnet/classify",
				Headers:  map[string]string{"X-Override": "armiger"},
			},
			{
				Name:     "skipped",
				Disabled: true,
				URL:      "http://unused:8080/classify",
			},
			{
				Name:               "guessit",
				Protocol:           ProtocolBitmagnet,
				URL:                "https://guessit.example.com/batch",
				AllowPrivate:       &allowPrivateFalse,
				MinConfidence:      &minConf,
				OverwriteBaseTitle: &overwriteTitle,
				DeleteTags:         []string{"custom-bad"},
			},
		}

		providers, err := cfg.ResolvedProviders()
		require.NoError(t, err)
		require.Len(t, providers, 2)

		assert.Equal(t, "armiger", providers[0].Name)
		assert.Equal(t, 4*time.Second, providers[0].Timeout)
		assert.Equal(t, "global-key", providers[0].APIKey)
		assert.Equal(t, map[string]string{"X-Global": "1", "X-Override": "armiger"}, providers[0].Headers)
		assert.True(t, providers[0].AllowPrivate)
		assert.Equal(t, []string{"armiger-mondrian-failed", "armiger-junk"}, providers[0].DeleteTags)

		assert.Equal(t, "guessit", providers[1].Name)
		assert.False(t, providers[1].AllowPrivate)
		assert.InDelta(t, 0.85, providers[1].MinConfidence, 0.0001)
		assert.True(t, providers[1].OverwriteBaseTitle)
		assert.Equal(t, []string{"custom-bad"}, providers[1].DeleteTags)
	})

	t.Run("validation rejects missing url, duplicate names, and invalid protocol or on_error", func(t *testing.T) {
		t.Parallel()

		noURL := NewDefaultConfig()
		noURL.Enabled = true
		_, err := noURL.ResolvedProviders()
		require.ErrorContains(t, err, "url is required")

		dup := NewDefaultConfig()
		dup.Providers = []ProviderConfig{
			{Name: "same", URL: "http://a:8080/classify"},
			{Name: "SAME", URL: "http://b:8080/classify"},
		}
		_, err = dup.ResolvedProviders()
		require.ErrorContains(t, err, "duplicate")

		badProto := NewDefaultConfig()
		badProto.Providers = []ProviderConfig{
			{Name: "p1", Protocol: "grpc", URL: "http://a:8080"},
		}
		_, err = badProto.ResolvedProviders()
		require.ErrorContains(t, err, "unsupported protocol")

		badOnErr := NewDefaultConfig()
		badOnErr.Providers = []ProviderConfig{
			{Name: "p1", OnError: "panic", URL: "http://a:8080"},
		}
		_, err = badOnErr.ResolvedProviders()
		require.ErrorContains(t, err, "invalid on_error")
	})
}
