package llm

import (
	"context"
	"net/http"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/batcher"
)

type Batcher struct {
	cfg     Config
	initErr error
	inner   *batcher.Batcher[Input, Output]
}

func NewClient(cfg Config, httpClient *http.Client) Classifier {
	norm := normalizeConfig(cfg)
	caller, initErr := newHTTPBatchCaller(norm, httpClient)

	var inner *batcher.Batcher[Input, Output]
	if initErr == nil {
		inner = batcher.New(batcher.Config{
			BatchSize:             norm.BatchSize,
			MaxBatchWait:          norm.MaxBatchWait,
			MaxConcurrentRequests: norm.MaxConcurrentRequests,
			RateLimit:             norm.RateLimit,
			RateLimitBurst:        norm.RateLimitBurst,
			Timeout:               norm.Timeout,
		}, caller.classifyBatch)
	}

	return &Batcher{
		cfg:     norm,
		initErr: initErr,
		inner:   inner,
	}
}

func (b *Batcher) Classify(ctx context.Context, input Input) (Output, error) {
	if b.initErr != nil {
		return Output{}, b.initErr
	}

	return b.inner.Execute(ctx, input)
}
