package classifier

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xeipuuv/gojsonschema"
	"gopkg.in/yaml.v3"
)

const webhookTestFlagAPIsEnabled = "apis_enabled"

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

func compileTestWebhookWorkflow(
	t *testing.T,
	cfg WebhookConfig,
	client *http.Client,
	actionYAML string,
) Runner {
	t.Helper()

	var workflowStep any

	require.NoError(t, yaml.Unmarshal([]byte(actionYAML), &workflowStep))

	if client == nil {
		client = newWebhookHTTPClient(cfg)
	}

	c := compiler{
		options: []compilerOption{
			compilerFeatures(defaultFeatures),
			celEnvOption,
		},
		dependencies: dependencies{
			webhookClient: client,
			webhookConfig: cfg,
		},
	}

	src := Source{
		FlagDefinitions: flagDefinitions{
			webhookTestFlagAPIsEnabled: FlagTypeBool,
		},
		Flags: Flags{
			webhookTestFlagAPIsEnabled: true,
		},
		Workflows: workflowSources{
			"default": []any{
				map[string]any{
					"set_content_type": "movie",
				},
				workflowStep,
			},
		},
	}

	r, err := c.Compile(src)
	require.NoError(t, err)

	return r
}

func TestWebhookAction_RequestAndApplyResponse(t *testing.T) {
	t.Parallel()

	const (
		expectedToken  = "Bearer secret-token"
		expectedTitle  = "Spirited Away"
		testInfoHash   = "0123456789abcdef0123456789abcdef01234567"
		testVideoExt   = "mkv"
		testReleaseTag = "anime"
		testURL        = "https://webhook.example.test/classify"
	)

	var capturedReq webhookRequest

	var capturedAuth string

	var capturedMethod string

	client := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			_ = r.Body.Close()
		}()

		capturedMethod = r.Method
		capturedAuth = r.Header.Get("Authorization")

		err := json.NewDecoder(r.Body).Decode(&capturedReq)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"content_type": "tv_show",
			"base_title": "Spirited Away",
			"year": 2001,
			"languages": ["ja", "en"],
			"add_tags": ["anime", "featured"],
			"remove_tags": ["old-tag"]
		}`))
	})

	cfg := WebhookConfig{
		AllowPrivate: true,
		Timeout:      2 * time.Second,
		MaxBodyBytes: defaultWebhookMaxBodyBytes,
	}

	workflowYAML := `
webhook:
  url: ` + testURL + `
  method: PUT
  headers:
    Authorization: "` + expectedToken + `"
`

	runner := compileTestWebhookWorkflow(t, cfg, client, workflowYAML)

	infoHash := protocol.MustParseID(testInfoHash)
	files := make([]model.TorrentFile, 120)

	for i := range files {
		files[i] = model.TorrentFile{
			Index:     uint(i),
			Path:      "Episode.mkv",
			Extension: model.NewNullString(testVideoExt),
			Size:      1024,
		}
	}

	torrent := model.Torrent{
		InfoHash:    infoHash,
		Name:        "Spirited.Away.2001.1080p",
		FilesStatus: model.FilesStatusMulti,
		Size:        122880,
		FilesCount:  model.NewNullUint(120),
		Files:       files,
	}

	res, err := runner.Run(context.Background(), "default", nil, torrent)
	require.NoError(t, err)

	assert.Equal(t, http.MethodPut, capturedMethod)
	assert.Equal(t, expectedToken, capturedAuth)
	assert.Equal(t, testInfoHash, capturedReq.Torrent.InfoHash)
	assert.Equal(t, "Spirited.Away.2001.1080p", capturedReq.Torrent.Name)
	assert.Len(t, capturedReq.Torrent.Files, maxWebhookRequestFiles)
	assert.Equal(t, string(model.ContentTypeMovie), capturedReq.Classification.ContentType)

	assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), res.ContentType)
	assert.Equal(t, model.NewNullString(expectedTitle), res.BaseTitle)
	assert.Equal(t, model.Year(2001), res.Date.Year)
	assert.Contains(t, res.Languages, model.Language("ja"))
	assert.Contains(t, res.Languages, model.Language("en"))
	assert.Contains(t, res.Tags, testReleaseTag)
	assert.Contains(t, res.Tags, "featured")
}

func TestWebhookAction_IncludesSwarmStatsAndAppliesEpisodes(t *testing.T) {
	t.Parallel()

	var capturedReq webhookRequest

	client := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			_ = r.Body.Close()
		}()

		if err := json.NewDecoder(r.Body).Decode(&capturedReq); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"content_type": "tv_show",
			"base_title": "Andor",
			"episodes": "S02E03",
			"confidence": 0.92
		}`))
	})

	runner := compileTestWebhookWorkflow(
		t,
		WebhookConfig{AllowPrivate: true},
		client,
		"webhook:\n  url: https://webhook.example.test/classify\n",
	)

	res, err := runner.Run(
		t.Context(),
		"default",
		nil,
		model.Torrent{
			InfoHash: protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"),
			Name:     "Andor.S02E03.1080p.mkv",
			Sources: []model.TorrentsTorrentSource{
				{
					Source:   "dht",
					Seeders:  model.NewNullUint(42),
					Leechers: model.NewNullUint(7),
				},
			},
		},
	)
	require.NoError(t, err)

	require.NotNil(t, capturedReq.Torrent.Seeders)
	require.NotNil(t, capturedReq.Torrent.Leechers)
	assert.Equal(t, uint(42), *capturedReq.Torrent.Seeders)
	assert.Equal(t, uint(7), *capturedReq.Torrent.Leechers)
	assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), res.ContentType)
	assert.Equal(t, model.NewNullString("Andor"), res.BaseTitle)
	assert.Equal(t, model.Episodes{}.AddEpisode(2, 3), res.Episodes)
}

func TestWebhookAction_ControlSignalsAndApplyResponseFalse(t *testing.T) {
	t.Parallel()

	const webhookYAML = "webhook:\n  url: https://webhook.example.test/hook\n"

	t.Run("delete true returns ErrDeleteTorrent", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"delete": true}`))
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: true},
			client,
			webhookYAML,
		)

		_, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "Delete.Me"})
		require.ErrorIs(t, err, classification.ErrDeleteTorrent)
	})

	t.Run("unmatched true returns ErrUnmatched", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"unmatched": true}`))
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: true},
			client,
			webhookYAML,
		)

		_, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "Unmatched"})
		require.ErrorIs(t, err, classification.ErrUnmatched)
	})

	t.Run("204 no content preserves classification", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: true},
			client,
			webhookYAML,
		)

		res, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "Keep.Me"})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), res.ContentType)
	})

	t.Run("apply_response false ignores non-JSON 200 body", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)

			_, _ = w.Write([]byte("ok"))
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: true},
			client,
			"webhook:\n  url: https://webhook.example.test/hook\n  apply_response: false\n",
		)

		res, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "Fire.And.Forget"})
		require.NoError(t, err)
		assert.Equal(t, int32(1), calls.Load())
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), res.ContentType)
	})
}

func TestWebhookAction_ErrorModesAndLimits(t *testing.T) {
	t.Parallel()

	const webhookURL = "https://webhook.example.test/hook"

	t.Run("non-2xx status obeys on_error unmatched ignore fail", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})

		cfg := WebhookConfig{AllowPrivate: true}

		unmatchedRunner := compileTestWebhookWorkflow(t, cfg, client, "webhook:\n  url: "+webhookURL+"\n")
		_, err := unmatchedRunner.Run(context.Background(), "default", nil, model.Torrent{Name: "Err"})
		require.ErrorIs(t, err, classification.ErrUnmatched)

		ignoreRunner := compileTestWebhookWorkflow(
			t,
			cfg,
			client,
			"webhook:\n  url: "+webhookURL+"\n  on_error: ignore\n",
		)
		res, err := ignoreRunner.Run(context.Background(), "default", nil, model.Torrent{Name: "Ignore"})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), res.ContentType)

		failRunner := compileTestWebhookWorkflow(
			t,
			cfg,
			client,
			"webhook:\n  url: "+webhookURL+"\n  on_error: fail\n",
		)
		_, err = failRunner.Run(context.Background(), "default", nil, model.Torrent{Name: "Fail"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "HTTP 500")
	})

	t.Run("oversized body fails with on_error fail", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"base_title":"`+strings.Repeat("a", 256)+`"}`)
		})

		cfg := WebhookConfig{
			AllowPrivate: true,
			MaxBodyBytes: 64,
		}
		runner := compileTestWebhookWorkflow(
			t,
			cfg,
			client,
			"webhook:\n  url: "+webhookURL+"\n  on_error: fail\n",
		)

		_, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "BigBody"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "max body size")
	})

	t.Run("timeout fails with on_error fail", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(150 * time.Millisecond):
				_, _ = w.Write([]byte(`{}`))
			}
		})

		cfg := WebhookConfig{AllowPrivate: true}
		runner := compileTestWebhookWorkflow(
			t,
			cfg,
			client,
			"webhook:\n  url: "+webhookURL+"\n  timeout: 20ms\n  on_error: fail\n",
		)

		_, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "Slow"})
		require.Error(t, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("invalid response tag obeys on_error fail", func(t *testing.T) {
		t.Parallel()

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"add_tags":["INVALID TAG WITH SPACES"]}`))
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: true},
			client,
			"webhook:\n  url: "+webhookURL+"\n  on_error: fail\n",
		)

		_, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "BadTag"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid webhook tag")
	})
}

func TestWebhookAction_APIsDisabledAndSecurityGuards(t *testing.T) {
	t.Parallel()

	t.Run("apis_enabled false skips webhook call", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)

			_, _ = w.Write([]byte(`{"delete":true}`))
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: true},
			client,
			"webhook:\n  url: https://webhook.example.test/hook\n",
		)

		res, err := runner.Run(
			context.Background(),
			"default",
			Flags{webhookTestFlagAPIsEnabled: false},
			model.Torrent{Name: "PrePersist"},
		)
		require.NoError(t, err)
		assert.Equal(t, int32(0), calls.Load())
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), res.ContentType)
	})

	t.Run("AllowPrivate false rejects private and loopback IPs including Dialer Control", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32

		client := newHandlerTestClient(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)

			_, _ = w.Write([]byte(`{}`))
		})

		runner := compileTestWebhookWorkflow(
			t,
			WebhookConfig{AllowPrivate: false},
			client,
			"webhook:\n  url: http://127.0.0.1:8080/hook\n  on_error: fail\n",
		)

		_, err := runner.Run(context.Background(), "default", nil, model.Torrent{Name: "Loopback"})
		require.Error(t, err)
		assert.Equal(t, int32(0), calls.Load())
		assert.Contains(t, err.Error(), "non-public IP")

		// Verify transport DialContext rejects private resolved IPs even when hostname is not an IP literal.
		realClient := newWebhookHTTPClient(WebhookConfig{AllowPrivate: false})
		transport, ok := realClient.Transport.(*http.Transport)
		require.True(t, ok)

		_, dialErr := transport.DialContext(context.Background(), "tcp", "10.0.0.1:80")
		require.Error(t, dialErr)
		assert.Contains(t, dialErr.Error(), "non-public IP")
	})

	t.Run("AllowedHosts enforces exact wildcard and redirect rules", func(t *testing.T) {
		t.Parallel()

		cfg := WebhookConfig{
			AllowPrivate: true,
			AllowedHosts: []string{"api.example.com", "*.trusted.local"},
		}

		okExact, err := parseWebhookHTTPURL("https://api.example.com/hook")
		require.NoError(t, err)
		require.NoError(t, validateWebhookURL(okExact, cfg))

		okWildcard, err := parseWebhookHTTPURL("https://sub.trusted.local/hook")
		require.NoError(t, err)
		require.NoError(t, validateWebhookURL(okWildcard, cfg))

		badSub, err := parseWebhookHTTPURL("https://badtrusted.local/hook")
		require.NoError(t, err)
		require.Error(t, validateWebhookURL(badSub, cfg))

		badHost, err := parseWebhookHTTPURL("https://evil.example.org/hook")
		require.NoError(t, err)
		require.Error(t, validateWebhookURL(badHost, cfg))

		client := newWebhookHTTPClient(cfg)
		redirectReq, err := http.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"https://evil.example.org/redirect",
			nil,
		)
		require.NoError(t, err)
		require.Error(t, client.CheckRedirect(redirectReq, []*http.Request{redirectReq}))
	})
}

func TestWebhookAction_CompileValidationAndJSONSchema(t *testing.T) {
	t.Parallel()

	invalidYAMLs := []struct {
		name string
		yaml string
	}{
		{
			name: "missing url",
			yaml: "webhook:\n  method: POST\n",
		},
		{
			name: "non-http scheme",
			yaml: "webhook:\n  url: file:///etc/passwd\n",
		},
		{
			name: "unsupported method",
			yaml: "webhook:\n  url: https://example.com/hook\n  method: GET\n",
		},
		{
			name: "invalid timeout duration",
			yaml: "webhook:\n  url: https://example.com/hook\n  timeout: notaduration\n",
		},
		{
			name: "invalid on_error value",
			yaml: "webhook:\n  url: https://example.com/hook\n  on_error: panic\n",
		},
	}

	for _, tc := range invalidYAMLs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var workflowStep any

			require.NoError(t, yaml.Unmarshal([]byte(tc.yaml), &workflowStep))

			c := compiler{
				options: []compilerOption{
					compilerFeatures(defaultFeatures),
					celEnvOption,
				},
			}

			_, err := c.Compile(Source{
				Workflows: workflowSources{
					"default": []any{workflowStep},
				},
			})
			require.Error(t, err)
		})
	}

	t.Run("valid workflow validates against DefaultJSONSchema", func(t *testing.T) {
		t.Parallel()

		schemaJSON, err := DefaultJSONSchema().MarshalJSON()
		require.NoError(t, err)

		docYAML := `
$schema: "https://bitmagnet.io/schemas/classifier-0.1.json"
workflows:
  default:
    - webhook:
        url: "https://classifier.example.com/hook"
        method: POST
        headers:
          X-Token: "secret"
        timeout: "3s"
        on_error: ignore
        apply_response: true
`

		var doc any

		require.NoError(t, yaml.Unmarshal([]byte(docYAML), &doc))

		docJSON, err := json.Marshal(doc)
		require.NoError(t, err)

		result, err := gojsonschema.Validate(
			gojsonschema.NewBytesLoader(schemaJSON),
			gojsonschema.NewBytesLoader(docJSON),
		)
		require.NoError(t, err)
		assert.True(t, result.Valid())
	})
}
