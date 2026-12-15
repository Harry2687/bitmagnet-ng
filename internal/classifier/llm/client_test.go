package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testEndpointBaseURL = "https://llm.example.test/v1"

func writeCompletionJSON(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")

	resp := chatCompletionResponse{
		Choices: []chatCompletionChoice{
			{
				Message: chatMessage{
					Role:    "assistant",
					Content: content,
				},
			},
		},
	}

	if err := json.NewEncoder(w).Encode(resp); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newTestHTTPClient(handler http.HandlerFunc) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			done := make(chan struct{})

			go func() {
				defer close(done)

				handler(rec, r)
			}()

			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-done:
				resp := rec.Result()
				resp.Request = r

				return resp, nil
			}
		}),
	}
}

func TestBuildInput_SortsLargestFilesAndCapsBudget(t *testing.T) {
	t.Parallel()

	files := make([]model.TorrentFile, 0, 25)
	for i := range 25 {
		files = append(files, model.TorrentFile{
			Index:     uint(i),
			Path:      fmt.Sprintf("folder/file-%02d-%s.mkv", i, strings.Repeat("x", 180)),
			Extension: model.NewNullString("mkv"),
			Size:      uint((i + 1) * 1000),
		})
	}

	input := BuildInput(model.Torrent{
		InfoHash: protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"),
		Name:     "Release.Pack",
		Size:     500000,
		Files:    files,
	}, "unknown", "")

	assert.Equal(t, uint(25), input.FilesCount)
	require.NotEmpty(t, input.Files)
	assert.LessOrEqual(t, len(input.Files), defaultMaxPromptFiles)
	assert.Equal(t, uint(25000), input.Files[0].Size)

	totalPathBytes := 0
	for _, f := range input.Files {
		totalPathBytes += len(f.Path)
	}

	assert.LessOrEqual(t, totalPathBytes, defaultMaxPromptFileBytes)
}

func TestBatcher_CoalescesConcurrentRequestsAndMapsByIndex(t *testing.T) {
	t.Parallel()

	var httpCalls atomic.Int32

	var capturedAuth string

	var capturedPath string

	httpClient := newTestHTTPClient(func(w http.ResponseWriter, r *http.Request) {
		httpCalls.Add(1)

		capturedAuth = r.Header.Get("Authorization")
		capturedPath = r.URL.Path

		defer func() {
			_ = r.Body.Close()
		}()

		var req chatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		var prompt batchUserPrompt
		if err := json.Unmarshal([]byte(req.Messages[1].Content), &prompt); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		results := make([]indexedOutput, 0, len(prompt.Items))

		for i := len(prompt.Items) - 1; i >= 0; i-- {
			item := prompt.Items[i]
			results = append(results, indexedOutput{
				Index: item.Index,
				Output: Output{
					ContentType: "movie",
					Title:       "Clean " + item.Name,
					Year:        2024,
					Confidence:  0.95,
				},
			})
		}

		contentBytes, err := json.Marshal(batchModelResponse{Results: results})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		writeCompletionJSON(w, string(contentBytes))
	})

	client := NewClient(Config{
		Enabled:               true,
		BaseURL:               testEndpointBaseURL,
		APIKey:                "sk-test-123",
		Model:                 "gpt-4o-mini",
		Timeout:               5 * time.Second,
		RateLimit:             time.Millisecond,
		RateLimitBurst:        10,
		MaxConcurrentRequests: 2,
		BatchSize:             4,
		MaxBatchWait:          200 * time.Millisecond,
	}, httpClient)

	const numCallers = 4

	var wg sync.WaitGroup

	outputs := make([]Output, numCallers)
	errs := make([]error, numCallers)

	for i := range numCallers {
		wg.Add(1)

		go func(idx int) {
			defer wg.Done()

			outputs[idx], errs[idx] = client.Classify(context.Background(), Input{
				Name: fmt.Sprintf("Torrent-%d", idx),
			})
		}(i)
	}

	wg.Wait()

	assert.Equal(t, int32(1), httpCalls.Load())
	assert.Equal(t, "Bearer sk-test-123", capturedAuth)
	assert.Equal(t, "/v1/chat/completions", capturedPath)

	for i := range numCallers {
		require.NoError(t, errs[i])
		assert.Equal(t, "movie", outputs[i].ContentType)
		assert.Equal(t, fmt.Sprintf("Clean Torrent-%d", i), outputs[i].Title)
		assert.InDelta(t, 0.95, outputs[i].Confidence, 0.001)
	}
}

func TestClient_HandlesMarkdownFenceSingleFallbackAndErrors(t *testing.T) {
	t.Parallel()

	t.Run(
		"strips think blocks and markdown code fence and omits Authorization when APIKey empty",
		func(t *testing.T) {
			t.Parallel()

			var authHeader string

			httpClient := newTestHTTPClient(func(w http.ResponseWriter, r *http.Request) {
				authHeader = r.Header.Get("Authorization")
				fenced := "<think>analyzing torrent name...</think>\n```json\n" +
					"{\"content_type\":\"game\",\"title\":\"Hades\",\"confidence\":1.4}\n```"
				writeCompletionJSON(w, fenced)
			})

			client := NewClient(Config{
				BaseURL:   testEndpointBaseURL,
				BatchSize: 1,
				RateLimit: time.Millisecond,
			}, httpClient)

			out, err := client.Classify(context.Background(), Input{Name: "Hades.v1.0-CODEX"})
			require.NoError(t, err)
			assert.Empty(t, authHeader)
			assert.Equal(t, "game", out.ContentType)
			assert.Equal(t, "Hades", out.Title)
			assert.InDelta(t, 1.0, out.Confidence, 0.0001)
		},
	)

	t.Run("malformed JSON returns error", func(t *testing.T) {
		t.Parallel()

		httpClient := newTestHTTPClient(func(w http.ResponseWriter, _ *http.Request) {
			writeCompletionJSON(w, "not-json")
		})

		client := NewClient(Config{
			BaseURL:   testEndpointBaseURL,
			BatchSize: 1,
			RateLimit: time.Millisecond,
		}, httpClient)

		_, err := client.Classify(context.Background(), Input{Name: "Broken"})
		require.Error(t, err)
	})

	t.Run("non-2xx status and oversized response return error", func(t *testing.T) {
		t.Parallel()

		errClient := newTestHTTPClient(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		})

		client := NewClient(Config{
			BaseURL:   testEndpointBaseURL,
			BatchSize: 1,
			RateLimit: time.Millisecond,
		}, errClient)

		_, err := client.Classify(context.Background(), Input{Name: "RateLimited"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "HTTP 429")

		bigClient := newTestHTTPClient(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("a", 512))
		})

		capped := NewClient(Config{
			BaseURL:      testEndpointBaseURL,
			BatchSize:    1,
			RateLimit:    time.Millisecond,
			MaxBodyBytes: 128,
		}, bigClient)

		_, err = capped.Classify(context.Background(), Input{Name: "Oversized"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "max body size")
	})
}

func TestBatcher_EnforcesConcurrencySemaphore(t *testing.T) {
	t.Parallel()

	var currentInFlight atomic.Int32

	var maxObserved atomic.Int32

	httpClient := newTestHTTPClient(func(w http.ResponseWriter, _ *http.Request) {
		cur := currentInFlight.Add(1)

		for {
			prev := maxObserved.Load()
			if cur <= prev || maxObserved.CompareAndSwap(prev, cur) {
				break
			}
		}

		time.Sleep(25 * time.Millisecond)
		currentInFlight.Add(-1)

		writeCompletionJSON(w, `{"results":[{"index":0,"content_type":"movie","title":"OK","confidence":0.9}]}`)
	})

	client := NewClient(Config{
		BaseURL:               testEndpointBaseURL,
		BatchSize:             1,
		MaxConcurrentRequests: 1,
		RateLimit:             time.Millisecond,
		RateLimitBurst:        10,
	}, httpClient)

	var wg sync.WaitGroup

	for range 3 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, err := client.Classify(context.Background(), Input{Name: "Item"})
			assert.NoError(t, err)
		}()
	}

	wg.Wait()

	assert.Equal(t, int32(1), maxObserved.Load())
}
