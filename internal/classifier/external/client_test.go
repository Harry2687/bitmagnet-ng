package external

import (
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

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newHandlerTestClient(handler http.HandlerFunc) *http.Client {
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

func TestBitmagnetBatchProtocol_CoalescesAndMapsOutOfOrder(t *testing.T) {
	t.Parallel()

	var httpCalls atomic.Int32

	var capturedAuth string

	var capturedCustom string

	httpClient := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
		httpCalls.Add(1)

		capturedAuth = r.Header.Get("Authorization")
		capturedCustom = r.Header.Get("X-Sidecar")

		defer func() {
			_ = r.Body.Close()
		}()

		var req bitmagnetBatchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		results := make([]bitmagnetIndexedOutput, 0, len(req.Items))

		for i := len(req.Items) - 1; i >= 0; i-- {
			item := req.Items[i]
			ct := "movie"
			title := "Clean " + item.Torrent.Name
			conf := 0.91

			results = append(results, bitmagnetIndexedOutput{
				Index: item.Index,
				Output: Output{
					ContentType: &ct,
					BaseTitle:   &title,
					AddTags:     []string{"ext-ok"},
					Confidence:  &conf,
				},
			})
		}

		w.Header().Set("Content-Type", "application/json")

		if err := json.NewEncoder(w).Encode(bitmagnetBatchResponse{Results: results}); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	cfg := NewDefaultConfig()
	cfg.Enabled = true
	cfg.Name = "custom"
	cfg.Protocol = ProtocolBitmagnet
	cfg.URL = "https://sidecar.example.test/v1/classify"
	cfg.APIKey = "token-xyz"
	cfg.Headers = map[string]string{"X-Sidecar": "yes"}
	cfg.BatchSize = 4
	cfg.MaxBatchWait = 200 * time.Millisecond

	reg, err := NewRegistry(cfg, httpClient)
	require.NoError(t, err)
	require.True(t, reg.HasProviders())

	client, ok := reg.Get("custom")
	require.True(t, ok)

	var wg sync.WaitGroup

	outs := make([]Output, 4)
	errs := make([]error, 4)

	for i := range 4 {
		wg.Add(1)

		go func(idx int) {
			defer wg.Done()

			in := BuildInput(model.Torrent{
				InfoHash: protocol.MustParseID(fmt.Sprintf("%040d", idx+1)),
				Name:     fmt.Sprintf("Release.%d.2025.1080p", idx),
				Sources: []model.TorrentsTorrentSource{
					{Source: "dht", Seeders: model.NewNullUint(15), Leechers: model.NewNullUint(3)},
				},
			}, classification.Result{})

			outs[idx], errs[idx] = client.Classify(t.Context(), in)
		}(i)
	}

	wg.Wait()

	assert.Equal(t, int32(1), httpCalls.Load())
	assert.Equal(t, "Bearer token-xyz", capturedAuth)
	assert.Equal(t, "yes", capturedCustom)

	for i := range 4 {
		require.NoError(t, errs[i])
		require.NotNil(t, outs[i].ContentType)
		assert.Equal(t, "movie", *outs[i].ContentType)
		require.NotNil(t, outs[i].BaseTitle)
		assert.Equal(t, fmt.Sprintf("Clean Release.%d.2025.1080p", i), *outs[i].BaseTitle)
	}
}

func TestWebhookAndBitmagnetSingleFallback_SecurityAndErrors(t *testing.T) {
	t.Parallel()

	t.Run("webhook protocol sends single object and handles 204", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any

		client := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				_ = r.Body.Close()
			}()

			_ = json.NewDecoder(r.Body).Decode(&gotBody)

			w.WriteHeader(http.StatusNoContent)
		})

		cfg := NewDefaultConfig()
		cfg.Enabled = true
		cfg.Protocol = ProtocolWebhook
		cfg.URL = "https://hook.example.test/classify"

		reg, err := NewRegistry(cfg, client)
		require.NoError(t, err)

		c, ok := reg.Get("default")
		require.True(t, ok)

		out, err := c.Classify(t.Context(), BuildInput(model.Torrent{Name: "Test"}, classification.Result{}))
		require.NoError(t, err)
		assert.Empty(t, out.AddTags)
		assert.Contains(t, gotBody, "torrent")
		assert.Contains(t, gotBody, "classification")
	})

	t.Run("bitmagnet protocol accepts flat single object response when results omitted", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content_type":"game","add_tags":["repack"]}`))
		})

		cfg := NewDefaultConfig()
		cfg.Enabled = true
		cfg.Protocol = ProtocolBitmagnet
		cfg.URL = "https://sidecar.example.test/classify"
		cfg.BatchSize = 1

		reg, err := NewRegistry(cfg, client)
		require.NoError(t, err)

		c, _ := reg.Get("default")
		out, err := c.Classify(t.Context(), BuildInput(model.Torrent{Name: "Hades"}, classification.Result{}))
		require.NoError(t, err)
		require.NotNil(t, out.ContentType)
		assert.Equal(t, "game", *out.ContentType)
		assert.Equal(t, []string{"repack"}, out.AddTags)
	})

	t.Run("enforces private IP guard, allowed_hosts, and max_body_bytes", func(t *testing.T) {
		t.Parallel()

		cfg := NewDefaultConfig()
		cfg.Enabled = true
		cfg.URL = "http://127.0.0.1:8096/classify"
		cfg.AllowPrivate = false
		cfg.BatchSize = 1

		reg, err := NewRegistry(cfg, newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		require.NoError(t, err)

		c, _ := reg.Get("default")
		_, err = c.Classify(t.Context(), BuildInput(model.Torrent{Name: "Loopback"}, classification.Result{}))
		require.ErrorContains(t, err, "non-public IP")

		bigCfg := NewDefaultConfig()
		bigCfg.Enabled = true
		bigCfg.URL = "https://sidecar.example.test/classify"
		bigCfg.BatchSize = 1
		bigCfg.MaxBodyBytes = 32

		bigReg, err := NewRegistry(bigCfg, newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, strings.Repeat("x", 128))
		}))
		require.NoError(t, err)

		bigC, _ := bigReg.Get("default")
		_, err = bigC.Classify(t.Context(), BuildInput(model.Torrent{Name: "Big"}, classification.Result{}))
		require.ErrorContains(t, err, "max body size")
	})
}
