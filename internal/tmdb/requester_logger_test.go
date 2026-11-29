package tmdb

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRequesterLogger_RedactsAPIKeyOnError(t *testing.T) {
	t.Parallel()

	const apiKey = "super-secret-api-key"

	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(200 * time.Millisecond):
		}
	}))
	defer srv.Close()

	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core).Sugar()

	r := requesterLogger{
		requester: requester{
			resty: resty.New().
				SetBaseURL(srv.URL).
				SetQueryParam("api_key", apiKey).
				SetRetryCount(1).
				SetRetryWaitTime(10 * time.Millisecond).
				SetTimeout(50 * time.Millisecond).
				SetLogger(redactingRestyLogger{logger: logger}),
		},
		logger: logger,
	}

	_, err := r.Request(t.Context(), "/authentication", nil, nil)
	if err == nil {
		t.Fatal("expected request to fail")
	}

	entries := logs.All()
	if len(entries) == 0 {
		t.Fatal("expected at least one log entry")
	}

	sawRedacted := false

	for _, e := range entries {
		if strings.Contains(e.Message, apiKey) {
			t.Fatalf("api key leaked in log message: %q", e.Message)
		}

		if strings.Contains(e.Message, "api_key=REDACTED") {
			sawRedacted = true
		}

		for _, f := range e.Context {
			serialized := f.Key + f.String + fmt.Sprintf("%v", f.Interface)
			if strings.Contains(serialized, apiKey) {
				t.Fatalf("api key leaked in log field %q", f.Key)
			}

			if strings.Contains(serialized, "api_key=REDACTED") {
				sawRedacted = true
			}
		}
	}

	if !sawRedacted {
		t.Fatal("expected redacted api_key marker in logs")
	}
}
