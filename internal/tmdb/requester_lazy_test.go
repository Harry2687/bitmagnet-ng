package tmdb

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestRequesterLazy_RetriesTransientInitFailureAndRedactsError(t *testing.T) {
	t.Parallel()

	const apiKey = "personal-secret-key"

	var attempts atomic.Int32

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	rl := &requesterLazy{
		config: Config{
			Enabled:        true,
			BaseURL:        "https://tmdb.invalid",
			APIKey:         apiKey,
			RateLimit:      time.Millisecond,
			RateLimitBurst: 10,
		},
		logger: zap.NewNop().Sugar(),
		now: func() time.Time {
			return now
		},
		initFn: func(_ context.Context, cfg Config, _ *zap.SugaredLogger) (Requester, bool, error) {
			if attempts.Add(1) == 1 {
				return nil, false, redactedError{
					err: errors.New(
						"Get \"https://tmdb.invalid/authentication?api_key=" +
							cfg.APIKey + "\": dial error",
					),
				}
			}

			client := resty.New().SetTransport(roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       http.NoBody,
					Header:     make(http.Header),
				}, nil
			}))

			return requester{resty: client}, false, nil
		},
	}

	// Pre-cancelled caller context must not poison init, and transient error is cached only for cooldown.
	cancelledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := rl.Request(cancelledCtx, "/movie/1", nil, nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), apiKey)
	assert.Contains(t, err.Error(), "api_key=REDACTED")

	// Within retry cooldown, cached transient error is returned without re-initializing.
	_, err = rl.Request(t.Context(), "/movie/1", nil, nil)
	require.Error(t, err)
	assert.Equal(t, int32(1), attempts.Load())

	// After cooldown elapses, initialization retries and succeeds.
	now = now.Add(initRetryCooldown + time.Second)
	res, err := rl.Request(t.Context(), "/movie/1", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, res.StatusCode())
	assert.Equal(t, int32(2), attempts.Load())
}
