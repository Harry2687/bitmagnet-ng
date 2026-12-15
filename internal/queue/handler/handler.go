package handler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

const (
	DefaultHandlerTimeout = 30 * time.Second
)

// Func is a function that Handlers execute for every Job on a queue
type Func func(ctx context.Context, job model.QueueJob) error

// Handler handles jobs on a queue
type Handler struct {
	Queue             string
	Concurrency       int
	CheckInterval     time.Duration
	JobTimeout        time.Duration
	TransientTimeouts bool
	Handle            Func
}

type transientError struct {
	err error
}

func (e transientError) Error() string {
	return e.err.Error()
}

func (e transientError) Unwrap() error {
	return e.err
}

// Transient marks an expected, retryable job error (such as transient network or peer misses)
// so the queue server logs it at DEBUG/WARN without emitting an ERROR stacktrace.
func Transient(err error) error {
	if err == nil {
		return nil
	}

	return transientError{err: err}
}

// IsTransient reports whether err was marked as a transient queue job error.
func IsTransient(err error) bool {
	var te transientError
	return errors.As(err, &te)
}

// Option is function that sets optional configuration for Handlers
type Option func(w *Handler)

// WithOptions sets one or more options on handler
func (h *Handler) WithOptions(opts ...Option) {
	for _, opt := range opts {
		opt(h)
	}
}

// JobTimeout configures handlers with a time deadline for every executed job
// The timeout is the amount of time that can be spent executing the handler's Func
// when a timeout is exceeded, the job fails and enters its retry phase
func JobTimeout(d time.Duration) Option {
	return func(h *Handler) {
		h.JobTimeout = d
	}
}

// TransientTimeouts marks handler execution timeouts as transient errors rather than
// unexpected ERROR-level failures.
func TransientTimeouts() Option {
	return func(h *Handler) {
		h.TransientTimeouts = true
	}
}

// Concurrency configures Queue handlers to process jobs concurrently
// the default concurrency is the number of (v)CPUs on the machine running Queue
func Concurrency(c int) Option {
	return func(h *Handler) {
		h.Concurrency = c
	}
}

// New creates new queue handlers for specific queues. This function is to be usued to create new Handlers for
// non-periodic jobs (most jobs). Use [NewPeriodic] to initialize handlers for periodic jobs.
func New(queue string, f Func, opts ...Option) (h Handler) {
	h = Handler{
		Handle:        f,
		Queue:         queue,
		CheckInterval: 30 * time.Second,
	}

	h.WithOptions(opts...)

	// default to running on as many goroutines as there are CPUs
	if h.Concurrency == 0 {
		Concurrency(runtime.NumCPU())(&h)
	}

	// always set a job timeout if none is set
	if h.JobTimeout == 0 {
		JobTimeout(DefaultHandlerTimeout)(&h)
	}

	return
}

// Exec executes handler functions with a concrete timeout
func Exec(ctx context.Context, handler Handler, job model.QueueJob) (err error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, handler.JobTimeout)
	defer cancel()

	errCh := make(chan error, 1)
	done := make(chan struct{}, 1)

	go func(runCtx context.Context) {
		defer func() {
			if x := recover(); x != nil {
				log.Printf("recovering from a panic in the job handler:\n%s", string(debug.Stack()))

				_, file, line, ok := runtime.Caller(1) // skip the first frame (panic itself)
				if ok && strings.Contains(file, "runtime/") {
					// The panic came from the runtime, most likely due to incorrect
					// map/slice usage. The parent frame should have the real trigger.
					_, file, line, ok = runtime.Caller(2)
				}

				// Include the file and line number info in the error, if runtime.Caller returned ok.
				if ok {
					errCh <- fmt.Errorf("panic [%s:%d]: %v", file, line, x)
				} else {
					errCh <- fmt.Errorf("panic: %v", x)
				}
			}

			done <- struct{}{}
		}()

		errCh <- handler.Handle(runCtx, job)
	}(timeoutCtx)

	select {
	case <-done:
		err = <-errCh
		if err != nil {
			err = fmt.Errorf("job failed to process: %w", err)
		}

	case <-timeoutCtx.Done():
		ctxErr := timeoutCtx.Err()

		switch {
		case errors.Is(ctxErr, context.DeadlineExceeded):
			err = fmt.Errorf("job exceeded its %s timeout: %w", handler.JobTimeout, ctxErr)
			if handler.TransientTimeouts {
				err = Transient(err)
			}
		case errors.Is(ctxErr, context.Canceled):
			err = ctxErr
		default:
			err = fmt.Errorf("job failed to process: %w", ctxErr)
		}
	}

	return err
}
