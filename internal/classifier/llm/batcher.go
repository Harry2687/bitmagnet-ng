package llm

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
	"golang.org/x/time/rate"
)

type batchResult struct {
	out Output
	err error
}

type batchItem struct {
	input Input
	resCh chan batchResult
}

type Batcher struct {
	cfg     Config
	caller  *httpBatchCaller
	initErr error
	limiter *rate.Limiter
	sem     *semaphore.Weighted

	mu      sync.Mutex
	pending []*batchItem
	timer   *time.Timer
}

func NewClient(cfg Config, httpClient *http.Client) Classifier {
	norm := normalizeConfig(cfg)
	caller, initErr := newHTTPBatchCaller(norm, httpClient)

	return &Batcher{
		cfg:     norm,
		caller:  caller,
		initErr: initErr,
		limiter: rate.NewLimiter(rate.Every(norm.RateLimit), norm.RateLimitBurst),
		sem:     semaphore.NewWeighted(int64(norm.MaxConcurrentRequests)),
	}
}

func (b *Batcher) Classify(ctx context.Context, input Input) (Output, error) {
	if b.initErr != nil {
		return Output{}, b.initErr
	}

	if err := ctx.Err(); err != nil {
		return Output{}, err
	}

	if b.cfg.BatchSize <= 1 {
		outs, err := b.executeBatch(ctx, []Input{input})
		if err != nil {
			return Output{}, err
		}

		if len(outs) == 0 {
			return Output{}, errors.New("empty LLM batch response")
		}

		return outs[0], nil
	}

	item := &batchItem{
		input: input,
		resCh: make(chan batchResult, 1),
	}

	b.enqueue(context.WithoutCancel(ctx), item)

	select {
	case res := <-item.resCh:
		return res.out, res.err
	case <-ctx.Done():
		return Output{}, ctx.Err()
	}
}

func (b *Batcher) enqueue(baseCtx context.Context, item *batchItem) {
	b.mu.Lock()
	b.pending = append(b.pending, item)

	if len(b.pending) >= b.cfg.BatchSize {
		batch := b.pending
		b.pending = nil

		if b.timer != nil {
			b.timer.Stop()
			b.timer = nil
		}

		b.mu.Unlock()

		go b.dispatchBatch(baseCtx, batch)

		return
	}

	if b.timer == nil {
		b.timer = time.AfterFunc(b.cfg.MaxBatchWait, func() {
			b.flushPending(baseCtx)
		})
	}

	b.mu.Unlock()
}

func (b *Batcher) flushPending(baseCtx context.Context) {
	b.mu.Lock()

	if len(b.pending) == 0 {
		b.timer = nil
		b.mu.Unlock()

		return
	}

	batch := b.pending
	b.pending = nil
	b.timer = nil
	b.mu.Unlock()

	b.dispatchBatch(baseCtx, batch)
}

func (b *Batcher) dispatchBatch(baseCtx context.Context, batch []*batchItem) {
	inputs := make([]Input, len(batch))
	for i, item := range batch {
		inputs[i] = item.input
	}

	batchCtx, cancel := context.WithTimeout(baseCtx, b.cfg.Timeout+b.cfg.MaxBatchWait)
	defer cancel()

	outs, err := b.executeBatch(batchCtx, inputs)
	for i, item := range batch {
		if err != nil {
			item.resCh <- batchResult{err: err}
			continue
		}

		if i >= len(outs) {
			item.resCh <- batchResult{err: errors.New("missing LLM output for batch item")}
			continue
		}

		item.resCh <- batchResult{out: outs[i]}
	}
}

func (b *Batcher) executeBatch(ctx context.Context, inputs []Input) ([]Output, error) {
	if err := b.sem.Acquire(ctx, 1); err != nil {
		return nil, err
	}
	defer b.sem.Release(1)

	if err := b.limiter.Wait(ctx); err != nil {
		return nil, err
	}

	return b.caller.classifyBatch(ctx, inputs)
}
