package classifier

import (
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/external"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/llm"
)

const (
	defaultWebhookTimeout      = 5 * time.Second
	maxWebhookTimeout          = 60 * time.Second
	defaultWebhookMaxBodyBytes = 64 * 1024
)

type WebhookConfig struct {
	AllowedHosts []string
	AllowPrivate bool
	Timeout      time.Duration
	MaxBodyBytes int64
}

type Config struct {
	Workflow    string
	Keywords    map[string][]string
	Extensions  map[string][]string
	Flags       map[string]any
	DeleteXxx   bool
	Concurrency int
	Webhook     WebhookConfig
	External    external.Config
	LLM         llm.Config
}

func NewDefaultConfig() Config {
	return Config{
		Workflow:    "default",
		Concurrency: 10,
		Webhook: WebhookConfig{
			AllowPrivate: true,
			Timeout:      defaultWebhookTimeout,
			MaxBodyBytes: defaultWebhookMaxBodyBytes,
		},
		External: external.NewDefaultConfig(),
		LLM:      llm.NewDefaultConfig(),
	}
}
