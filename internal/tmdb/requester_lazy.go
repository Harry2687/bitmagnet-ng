package tmdb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/concurrency"
	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
	"golang.org/x/sync/semaphore"
	"golang.org/x/time/rate"
)

const (
	initTimeout       = 15 * time.Second
	initRetryCooldown = 30 * time.Second
)

var errTMDBDisabled = errors.New("TMDB is disabled")

// requesterLazy defers instantiation of the requester until the first request is made,
// retrying transient initialization errors instead of poisoning the process permanently.
type requesterLazy struct {
	mu          sync.Mutex
	config      Config
	logger      *zap.SugaredLogger
	requester   Requester
	permanent   error
	lastErr     error
	lastAttempt time.Time
	inFlight    bool
	initDone    chan struct{}
	now         func() time.Time
	initFn      func(context.Context, Config, *zap.SugaredLogger) (Requester, error, error)
}

func (r *requesterLazy) Request(
	ctx context.Context,
	path string,
	queryParams map[string]string,
	result interface{},
) (*resty.Response, error) {
	req, err := r.getRequester(ctx)
	if err != nil {
		return nil, err
	}

	return req.Request(ctx, path, queryParams, result)
}

func (r *requesterLazy) getRequester(ctx context.Context) (Requester, error) {
	for {
		r.mu.Lock()
		if r.requester != nil {
			req := r.requester
			r.mu.Unlock()

			return req, nil
		}

		if r.permanent != nil {
			err := r.permanent
			r.mu.Unlock()

			return nil, err
		}

		nowFn := r.now
		if nowFn == nil {
			nowFn = time.Now
		}

		now := nowFn()
		if r.inFlight {
			if r.lastErr != nil {
				err := r.lastErr
				r.mu.Unlock()

				return nil, err
			}

			waitCh := r.initDone
			r.mu.Unlock()

			select {
			case <-waitCh:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		if r.lastErr != nil && now.Sub(r.lastAttempt) < initRetryCooldown {
			err := r.lastErr
			r.mu.Unlock()

			return nil, err
		}

		r.inFlight = true
		r.initDone = make(chan struct{})
		r.mu.Unlock()

		initFn := r.initFn
		if initFn == nil {
			initFn = newRequester
		}

		initCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), initTimeout)
		req, permErr, err := initFn(initCtx, r.config, r.logger)
		cancel()

		r.mu.Lock()
		r.inFlight = false
		r.lastAttempt = nowFn()

		if permErr != nil {
			r.permanent = permErr
		} else if err != nil {
			r.lastErr = err
		} else {
			r.requester = req
			r.lastErr = nil
		}

		doneCh := r.initDone
		r.initDone = nil
		r.mu.Unlock()

		if doneCh != nil {
			close(doneCh)
		}

		if permErr != nil {
			return nil, permErr
		}

		if err != nil {
			return nil, err
		}

		return req, nil
	}
}

func newRequester(
	ctx context.Context,
	config Config,
	logger *zap.SugaredLogger,
) (req Requester, permanentErr error, transientErr error) {
	if !config.Enabled {
		return nil, errTMDBDisabled, nil
	}

	if config.APIKey == defaultTmdbAPIKey {
		logger.Warnln(
			"you are using the default TMDB api key; TMDB requests will be limited to 1 per second; " +
				"to remove this warning please configure a personal TMDB api key",
		)

		config.RateLimit = time.Second
		config.RateLimitBurst = 8
	}

	maxConcurrent := config.MaxConcurrentRequests
	if maxConcurrent <= 0 {
		maxConcurrent = defaultMaxConcurrentRequests
	}

	restyClient := resty.New().
		SetBaseURL(config.BaseURL).
		SetQueryParam("api_key", config.APIKey).
		SetRetryCount(3).
		SetRetryWaitTime(2 * time.Second).
		SetRetryMaxWaitTime(20 * time.Second).
		SetTimeout(10 * time.Second).
		AddRetryCondition(func(res *resty.Response, err error) bool {
			if err != nil {
				return true
			}

			if res == nil {
				return false
			}

			return res.StatusCode() == http.StatusTooManyRequests || res.StatusCode() >= http.StatusInternalServerError
		}).
		SetRetryAfter(func(_ *resty.Client, res *resty.Response) (time.Duration, error) {
			if res == nil {
				return 0, nil
			}

			if raw := strings.TrimSpace(res.Header().Get("Retry-After")); raw != "" {
				if secs, parseErr := strconv.Atoi(raw); parseErr == nil && secs > 0 {
					return min(time.Duration(secs)*time.Second, 30*time.Second), nil
				}
			}

			return 0, nil
		}).
		SetLogger(redactingRestyLogger{logger: logger})

	r := requesterLogger{
		requester: requesterFailFast{
			requester: requesterSemaphore{
				requester: requesterLimiter{
					requester: requester{
						resty: restyClient,
					},
					limiter: rate.NewLimiter(rate.Every(config.RateLimit), config.RateLimitBurst),
				},
				semaphore: semaphore.NewWeighted(int64(maxConcurrent)),
			},
			isUnauthorized: &concurrency.AtomicValue[bool]{},
		},
		logger: logger,
	}

	err := client{r}.ValidateAPIKey(ctx)
	if errors.Is(err, ErrUnauthorized) {
		if config.APIKey == defaultTmdbAPIKey {
			return nil, fmt.Errorf("default api key is invalid: %w", err), nil
		}

		logger.Errorw("invalid api key, falling back to default", "error", err)

		config.APIKey = defaultTmdbAPIKey

		return newRequester(ctx, config, logger)
	}

	if err != nil {
		return nil, nil, err
	}

	return r, nil, nil
}
