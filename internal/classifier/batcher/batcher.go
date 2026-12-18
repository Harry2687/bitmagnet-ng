package batcher

import (
	"context"
	"errors"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"
	"golang.org/x/time/rate"
)

// Config controls batching, concurrency, rate limiting, and dispatch timeouts.
type Config struct {
	BatchSize             int
	MaxBatchWait          time.Duration
	MaxConcurrentRequests int
	RateLimit             time.Duration
	RateLimitBurst        int
	Timeout               time.Duration
}

// Func executes a batch of inputs and returns one output per input in positional order.
type Func[In, Out any] func(ctx context.Context, inputs []In) ([]Out, error)

type batchResult[Out any] struct {
	out Out
	err error
}

type batchItem[In, Out any] struct {
	input In
	resCh chan batchResult[Out]
}

// Batcher coalesces concurrent single-item calls into bounded batches.
type Batcher[In, Out any] struct {
	cfg     Config
	fn      Func[In, Out]
	limiter *rate.Limiter
	sem     *semaphore.Weighted

	mu      sync.Mutex
	pending []*batchItem[In, Out]
	timer   *time.Timer
}

// New constructs a Batcher with the provided configuration and batch callback.
func New[In, Out any](cfg Config, fn Func[In, Out]) *Batcher[In, Out] {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 1
	}

	if cfg.MaxBatchWait <= 0 && cfg.BatchSize > 1 {
		cfg.MaxBatchWait = 50 * time.Millisecond
	}

	var limiter *rate.Limiter

	if cfg.RateLimit > 0 {
		burst := cfg.RateLimitBurst
		if burst <= 0 {
			burst = 1
		}

		limiter = rate.NewLimiter(rate.Every(cfg.RateLimit), burst)
	}

	var sem *semaphore.Weighted
	if cfg.MaxConcurrentRequests > 0 {
		sem = semaphore.NewWeighted(int64(cfg.MaxConcurrentRequests))
	}

	return &Batcher[In, Out]{
		cfg:     cfg,
		fn:      fn,
		limiter: limiter,
		sem:     sem,
	}
}

// Execute submits a single input, coalescing with concurrent callers when BatchSize > 1.
func (b *Batcher[In, Out]) Execute(ctx context.Context, input In) (Out, error) {
	var zero Out

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	if b.fn == nil {
		return zero, errors.New("batcher function is nil")
	}

	if b.cfg.BatchSize <= 1 {
		outs, err := b.executeBatch(ctx, []In{input})
		if err != nil {
			return zero, err
		}

		if len(outs) == 0 {
			return zero, errors.New("empty batch response")
		}

		return outs[0], nil
	}

	item := &batchItem[In, Out]{
		input: input,
		resCh: make(chan batchResult[Out], 1),
	}

	b.enqueue(context.WithoutCancel(ctx), item)

	select {
	case res := <-item.resCh:
		return res.out, res.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

func (b *Batcher[In, Out]) enqueue(baseCtx context.Context, item *batchItem[In, Out]) {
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

func (b *Batcher[In, Out]) flushPending(baseCtx context.Context) {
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

func (b *Batcher[In, Out]) dispatchBatch(baseCtx context.Context, batch []*batchItem[In, Out]) {
	inputs := make([]In, len(batch))
	for i, item := range batch {
		inputs[i] = item.input
	}

	batchCtx := baseCtx

	var cancel context.CancelFunc
	if b.cfg.Timeout > 0 {
		batchCtx, cancel = context.WithTimeout(baseCtx, b.cfg.Timeout+b.cfg.MaxBatchWait)
		defer cancel()
	}

	outs, err := b.executeBatch(batchCtx, inputs)
	for i, item := range batch {
		if err != nil {
			item.resCh <- batchResult[Out]{err: err}
			continue
		}

		if i >= len(outs) {
			item.resCh <- batchResult[Out]{err: errors.New("missing output for batch item")}
			continue
		}

		item.resCh <- batchResult[Out]{out: outs[i]}
	}
}

func (b *Batcher[In, Out]) executeBatch(ctx context.Context, inputs []In) ([]Out, error) {
	if b.sem != nil {
		if err := b.sem.Acquire(ctx, 1); err != nil {
			return nil, err
		}
		defer b.sem.Release(1)
	}

	if b.limiter != nil {
		if err := b.limiter.Wait(ctx); err != nil {
			return nil, err
		}
	}

	return b.fn(ctx, inputs)
}
