package external

import (
	"context"
	"fmt"
	"net/http"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/batcher"
)

type providerClient struct {
	cfg     ResolvedProvider
	batcher *batcher.Batcher[Input, Output]
}

func (c *providerClient) Classify(ctx context.Context, input Input) (Output, error) {
	return c.batcher.Execute(ctx, input)
}

func (c *providerClient) Config() ResolvedProvider {
	return c.cfg
}

// Registry holds initialized external classifier clients in configured execution order.
type Registry struct {
	ordered []Classifier
	byName  map[string]Classifier
}

// NewRegistry validates cfg and initializes batched clients for every active provider.
func NewRegistry(cfg Config, httpClient *http.Client) (*Registry, error) {
	providers, err := cfg.ResolvedProviders()
	if err != nil {
		return nil, err
	}

	ordered := make([]Classifier, 0, len(providers))
	byName := make(map[string]Classifier, len(providers))

	for _, p := range providers {
		client := httpClient
		if client == nil {
			client = NewHTTPClient(p.AllowPrivate, p.AllowedHosts)
		}

		callFn, batchSize, err := selectProtocol(p, client)
		if err != nil {
			return nil, fmt.Errorf("external classifier %q: %w", p.Name, err)
		}

		b := batcher.New(batcher.Config{
			BatchSize:             batchSize,
			MaxBatchWait:          p.MaxBatchWait,
			MaxConcurrentRequests: p.MaxConcurrentRequests,
			RateLimit:             p.RateLimit,
			RateLimitBurst:        p.RateLimitBurst,
			Timeout:               p.Timeout,
		}, callFn)

		pc := &providerClient{
			cfg:     p,
			batcher: b,
		}
		ordered = append(ordered, pc)
		byName[p.Name] = pc
	}

	return &Registry{
		ordered: ordered,
		byName:  byName,
	}, nil
}

func selectProtocol(
	p ResolvedProvider,
	client *http.Client,
) (batcher.Func[Input, Output], int, error) {
	switch p.Protocol {
	case ProtocolBitmagnet:
		return func(ctx context.Context, inputs []Input) ([]Output, error) {
			return callBitmagnetBatch(ctx, client, p, inputs)
		}, p.BatchSize, nil
	case ProtocolWebhook:
		return func(ctx context.Context, inputs []Input) ([]Output, error) {
			return callWebhookSingle(ctx, client, p, inputs)
		}, 1, nil
	case ProtocolArmiger:
		if isArmigerStandaloneEndpoint(p) {
			return func(ctx context.Context, inputs []Input) ([]Output, error) {
				return callArmigerStandalone(ctx, client, p, inputs)
			}, 1, nil
		}

		return func(ctx context.Context, inputs []Input) ([]Output, error) {
			return callArmigerBatch(ctx, client, p, inputs)
		}, p.BatchSize, nil
	default:
		return nil, 0, fmt.Errorf("unsupported protocol %q", p.Protocol)
	}
}

// Get looks up a configured external classifier by provider name.
func (r *Registry) Get(name string) (Classifier, bool) {
	if r == nil {
		return nil, false
	}

	c, ok := r.byName[name]

	return c, ok
}

// All returns all configured external classifiers in execution order.
func (r *Registry) All() []Classifier {
	if r == nil || len(r.ordered) == 0 {
		return nil
	}

	out := make([]Classifier, len(r.ordered))
	copy(out, r.ordered)

	return out
}

// HasProviders reports whether the registry contains at least one active provider.
func (r *Registry) HasProviders() bool {
	return r != nil && len(r.ordered) > 0
}
