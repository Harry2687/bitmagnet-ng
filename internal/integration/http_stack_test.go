//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth/authfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/bittorrent"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/blocking/blockingfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classifierfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/databasefx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/migrations"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/dhtcrawler/dhtcrawlerfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/gql/gqlfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/health/healthfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver/httpserverfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer/importerfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/logging/loggingfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/matchlab"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/metrics/metricsfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/omdb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/processor/processorfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/dht/dhtfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo/metainfofx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/prowlarr"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/queue/queuefx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/rss"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch/savedsearchfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/telemetry/telemetryfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/theporndb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb/tmdbfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab/torznabfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/validation/validationfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/version/versionfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/webui"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker/workerfx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

const (
	integrationAdminUser = "admin"
	integrationAdminPass = "Password123!"
	integrationJWTHeader = "Authorization"
	integrationJSONType  = "application/json"
	authRequiredErr      = "authentication required"
	importedTorrentName  = "Ubuntu 24.04 Integration Test ISO"
	importedInfoHash     = "0123456789abcdef0123456789abcdef01234567"
	gqlInputField        = "input"
	gqlNameField         = "name"
)

type gqlError struct {
	Message string `json:"message"`
}

type gqlEnvelope struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

type loginUser struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

type loginResult struct {
	Token string    `json:"token"`
	User  loginUser `json:"user"`
}

type loginAuthPayload struct {
	Login loginResult `json:"login"`
}

type loginResponse struct {
	Auth loginAuthPayload `json:"auth"`
}

type createAPIKeyResult struct {
	Token string `json:"token"`
}

type createAPIKeyAuthPayload struct {
	CreateAPIKey createAPIKeyResult `json:"createAPIKey"`
}

type createAPIKeyResponse struct {
	Auth createAPIKeyAuthPayload `json:"auth"`
}

func startLiveServer(t *testing.T, workers []string, basePath string, extraEnv map[string]string) string {
	t.Helper()

	cfg, dbName := createScratchDB(t, "bitmagnet_http")

	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := ln.Addr().String()
	require.NoError(t, ln.Close())

	t.Setenv("POSTGRES_HOST", cfg.Host)
	t.Setenv("POSTGRES_PORT", cfg.Port)
	t.Setenv("POSTGRES_USER", cfg.User)
	t.Setenv("POSTGRES_PASSWORD", cfg.Password)
	t.Setenv("POSTGRES_NAME", dbName)
	t.Setenv("HTTP_SERVER_LOCAL_ADDRESS", addr)
	t.Setenv("TMDB_ENABLED", "false")
	t.Setenv("LOG_LEVEL", "error")

	if basePath != "" {
		t.Setenv("HTTP_SERVER_BASE_PATH", basePath)
	}

	for k, v := range extraEnv {
		t.Setenv(k, v)
	}

	var reg worker.Registry

	app := fx.New(
		fx.NopLogger,
		authfx.New(),
		bittorrent.NewFX(),
		blockingfx.New(),
		classifierfx.New(),
		configfx.New(),
		dhtcrawlerfx.New(),
		dhtfx.New(),
		databasefx.New(),
		gqlfx.New(),
		healthfx.New(),
		httpserverfx.New(),
		importerfx.New(),
		loggingfx.New(),
		matchlab.NewFX(),
		metainfofx.New(),
		metricsfx.New(),
		omdb.NewFX(),
		processorfx.New(),
		prowlarr.NewFX(),
		queuefx.New(),
		rss.NewFX(),
		savedsearchfx.New(),
		telemetryfx.New(),
		theporndb.NewFX(),
		tmdbfx.New(),
		torznabfx.New(),
		validationfx.New(),
		versionfx.New(),
		workerfx.New(),
		fx.Provide(webui.New),
		fx.Decorate(migrations.NewDecorator),
		fx.Populate(&reg),
	)

	startCtx, startCancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer startCancel()

	require.NoError(t, app.Start(startCtx))
	require.NoError(t, reg.Enable(workers...))

	serverCtx, serverCancel := context.WithCancel(t.Context())
	require.NoError(t, reg.Start(serverCtx))

	t.Cleanup(func() {
		serverCancel()

		stopCtx, stopCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer stopCancel()

		_ = reg.Stop(stopCtx)
		_ = app.Stop(stopCtx)
	})

	baseURL := "http://" + addr + basePath
	waitForStatus(t, baseURL+"/status")

	return baseURL
}

func waitForStatus(t *testing.T, statusURL string) {
	t.Helper()

	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(20 * time.Second)

	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, statusURL, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)

		cancel()

		if err == nil {
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				return
			}
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s to return 200 OK", statusURL)
}

func doHTTPRequest(
	t *testing.T,
	method string,
	rawURL string,
	body io.Reader,
	headers map[string]string,
) (int, http.Header, []byte) {
	t.Helper()

	client := &http.Client{Timeout: 10 * time.Second}

	req, err := http.NewRequestWithContext(t.Context(), method, rawURL, body)
	require.NoError(t, err)

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	payload, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, resp.Header, payload
}

func doGraphQL(
	t *testing.T,
	endpoint string,
	token string,
	query string,
	variables map[string]any,
) gqlEnvelope {
	t.Helper()

	bodyBytes, err := json.Marshal(map[string]any{
		"query":     query,
		"variables": variables,
	})
	require.NoError(t, err)

	headers := map[string]string{
		"Content-Type": integrationJSONType,
		"Accept":       integrationJSONType,
	}
	if token != "" {
		headers[integrationJWTHeader] = "Bearer " + token
	}

	status, _, raw := doHTTPRequest(t, http.MethodPost, endpoint, bytes.NewReader(bodyBytes), headers)
	require.Equal(t, http.StatusOK, status, "unexpected HTTP status for GraphQL: %s", string(raw))

	var env gqlEnvelope

	require.NoError(t, json.Unmarshal(raw, &env))

	return env
}

//nolint:paralleltest // subtests mutate process environment via t.Setenv for config resolution
func TestHTTPStackIntegration(t *testing.T) {
	t.Run("root path with auth, GraphQL, Torznab, import, feeds, metrics, and revocation", func(t *testing.T) {
		baseURL := startLiveServer(
			t,
			[]string{"http_server", "queue_server"},
			"",
			map[string]string{
				"AUTH_ENABLED":                "true",
				"AUTH_JWT_SECRET":             "integration-test-jwt-secret-0123456789",
				"AUTH_INITIAL_ADMIN_USERNAME": integrationAdminUser,
				"AUTH_INITIAL_ADMIN_PASSWORD": integrationAdminPass,
			},
		)

		verifyStatusAndSecurityHeaders(t, baseURL)
		verifyUnauthenticatedAccess(t, baseURL)

		token := loginGraphQL(t, baseURL+"/graphql", integrationAdminUser, integrationAdminPass)
		apiKey := createAPIKeyGraphQL(t, baseURL+"/graphql", token)

		verifyAuthenticatedGraphQLAndTorznab(t, baseURL, token, apiKey)
		importAndVerifySearchAndFeed(t, baseURL, token, apiKey)
		verifyMetricsAndRevocation(t, baseURL, token)
	})

	t.Run("serves all endpoints under http_server.base_path prefix", func(t *testing.T) {
		baseURL := startLiveServer(
			t,
			[]string{"http_server"},
			"/bitmagnet",
			map[string]string{
				"AUTH_ENABLED": "false",
			},
		)

		status, _, _ := doHTTPRequest(t, http.MethodGet, baseURL+"/status", nil, nil)
		assert.Equal(t, http.StatusOK, status)

		capsStatus, _, capsBody := doHTTPRequest(t, http.MethodGet, baseURL+"/torznab/api?t=caps", nil, nil)
		assert.Equal(t, http.StatusOK, capsStatus)
		assert.Contains(t, string(capsBody), "<caps")

		gqlEnv := doGraphQL(t, baseURL+"/graphql", "", `query { version }`, nil)
		require.Empty(t, gqlEnv.Errors)
		assert.Contains(t, string(gqlEnv.Data), "version")

		noRedirectClient := &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}

		req, reqErr := http.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			strings.TrimSuffix(baseURL, "/bitmagnet")+"/",
			nil,
		)
		require.NoError(t, reqErr)

		redirResp, redirErr := noRedirectClient.Do(req)
		require.NoError(t, redirErr)
		defer redirResp.Body.Close()

		assert.Equal(t, http.StatusMovedPermanently, redirResp.StatusCode)
		assert.Equal(t, "/bitmagnet/webui/", redirResp.Header.Get("Location"))
	})
}

func verifyStatusAndSecurityHeaders(t *testing.T, baseURL string) {
	t.Helper()

	status, headers, _ := doHTTPRequest(t, http.MethodGet, baseURL+"/status", nil, nil)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "nosniff", headers.Get("X-Content-Type-Options"))
	assert.Equal(t, "SAMEORIGIN", headers.Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", headers.Get("Referrer-Policy"))
	assert.NotEmpty(t, headers.Get("Permissions-Policy"))
}

func verifyUnauthenticatedAccess(t *testing.T, baseURL string) {
	t.Helper()

	torznabStatus, _, _ := doHTTPRequest(t, http.MethodGet, baseURL+"/torznab/api?t=caps", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, torznabStatus)

	metricsStatus, _, _ := doHTTPRequest(t, http.MethodGet, baseURL+"/metrics", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, metricsStatus)

	importStatus, _, _ := doHTTPRequest(t, http.MethodPost, baseURL+"/import", strings.NewReader("{}"), nil)
	assert.Equal(t, http.StatusUnauthorized, importStatus)

	unauthGQL := doGraphQL(
		t,
		baseURL+"/graphql",
		"",
		`query { torrentContent { search(input: { limit: 1 }) { totalCount } } }`,
		nil,
	)
	require.NotEmpty(t, unauthGQL.Errors)
	assert.Contains(t, unauthGQL.Errors[0].Message, authRequiredErr)
}

func loginGraphQL(t *testing.T, endpoint, username, password string) string {
	t.Helper()

	env := doGraphQL(
		t,
		endpoint,
		"",
		`mutation Login($u: String!, $p: String!) {
			auth { login(username: $u, password: $p) { token user { username role } } }
		}`,
		map[string]any{"u": username, "p": password},
	)
	require.Empty(t, env.Errors)

	var res loginResponse

	require.NoError(t, json.Unmarshal(env.Data, &res))
	require.NotEmpty(t, res.Auth.Login.Token)
	assert.Equal(t, username, res.Auth.Login.User.Username)
	assert.Equal(t, integrationAdminUser, res.Auth.Login.User.Role)

	return res.Auth.Login.Token
}

func createAPIKeyGraphQL(t *testing.T, endpoint, token string) string {
	t.Helper()

	env := doGraphQL(
		t,
		endpoint,
		token,
		`mutation CreateKey($input: AuthCreateAPIKeyInput!) {
			auth { createAPIKey(input: $input) { token apiKey { id name } } }
		}`,
		map[string]any{
			gqlInputField: map[string]any{
				gqlNameField: "ci-integration-key",
				"role":       "admin",
			},
		},
	)
	require.Empty(t, env.Errors)

	var res createAPIKeyResponse

	require.NoError(t, json.Unmarshal(env.Data, &res))
	require.NotEmpty(t, res.Auth.CreateAPIKey.Token)

	return res.Auth.CreateAPIKey.Token
}

func verifyAuthenticatedGraphQLAndTorznab(t *testing.T, baseURL, token, apiKey string) {
	t.Helper()

	versionEnv := doGraphQL(t, baseURL+"/graphql", token, `query { version }`, nil)
	require.Empty(t, versionEnv.Errors)
	assert.Contains(t, string(versionEnv.Data), "version")

	capsStatus, _, capsBody := doHTTPRequest(
		t,
		http.MethodGet,
		baseURL+"/torznab/api?t=caps&apikey="+apiKey,
		nil,
		nil,
	)
	assert.Equal(t, http.StatusOK, capsStatus)
	assert.Contains(t, string(capsBody), "<caps")
}

func importAndVerifySearchAndFeed(t *testing.T, baseURL, token, apiKey string) {
	t.Helper()

	payload := map[string]any{
		"source":      "integration-test",
		"infoHash":    importedInfoHash,
		gqlNameField:  importedTorrentName,
		"size":        1048576,
		"contentType": "software",
		"tags":        []string{"linux"},
	}
	line, err := json.Marshal(payload)
	require.NoError(t, err)

	importStatus, _, importBody := doHTTPRequest(
		t,
		http.MethodPost,
		baseURL+"/import",
		bytes.NewReader(append(line, '\n')),
		map[string]string{
			integrationJWTHeader: "Bearer " + token,
			"Content-Type":       "application/x-ndjson",
		},
	)
	assert.Equal(t, http.StatusOK, importStatus, string(importBody))
	assert.Contains(t, string(importBody), "1 items imported")

	require.Eventually(t, func() bool {
		searchEnv := doGraphQL(
			t,
			baseURL+"/graphql",
			token,
			`query Search($input: TorrentContentSearchQueryInput!) {
				torrentContent { search(input: $input) { items { infoHash torrent { name } } } }
			}`,
			map[string]any{
				gqlInputField: map[string]any{
					"queryString": "Ubuntu",
					"limit":       10,
				},
			},
		)

		return len(searchEnv.Errors) == 0 && strings.Contains(string(searchEnv.Data), importedTorrentName)
	}, 45*time.Second, 250*time.Millisecond)

	savedEnv := doGraphQL(
		t,
		baseURL+"/graphql",
		token,
		`mutation CreateSaved($input: SavedSearchCreateInput!) {
			savedSearch { create(input: $input) { id slug } }
		}`,
		map[string]any{
			gqlInputField: map[string]any{
				gqlNameField:  "Ubuntu Feed",
				"slug":        "ubuntu-feed",
				"feedEnabled": true,
				"feedLimit":   20,
				"queryParams": map[string]any{
					"queryString": "Ubuntu",
				},
			},
		},
	)
	require.Empty(t, savedEnv.Errors)

	feedStatus, _, feedBody := doHTTPRequest(
		t,
		http.MethodGet,
		baseURL+"/feeds/ubuntu-feed?apikey="+apiKey,
		nil,
		nil,
	)
	assert.Equal(t, http.StatusOK, feedStatus)
	assert.Contains(t, string(feedBody), "<rss")
	assert.Contains(t, string(feedBody), importedTorrentName)
}

func verifyMetricsAndRevocation(t *testing.T, baseURL, token string) {
	t.Helper()

	metricsStatus, _, metricsBody := doHTTPRequest(
		t,
		http.MethodGet,
		baseURL+"/metrics",
		nil,
		map[string]string{integrationJWTHeader: "Bearer " + token},
	)
	assert.Equal(t, http.StatusOK, metricsStatus)
	assert.Contains(t, string(metricsBody), "go_goroutines")

	logoutStatus, _, _ := doHTTPRequest(
		t,
		http.MethodPost,
		baseURL+"/auth/logout",
		nil,
		map[string]string{integrationJWTHeader: "Bearer " + token},
	)
	assert.Equal(t, http.StatusNoContent, logoutStatus)

	revokedEnv := doGraphQL(t, baseURL+"/graphql", token, `query { auth { apiKeys { id } } }`, nil)
	require.NotEmpty(t, revokedEnv.Errors)
	assert.Contains(t, revokedEnv.Errors[0].Message, authRequiredErr)

	freshToken := loginGraphQL(t, baseURL+"/graphql", integrationAdminUser, integrationAdminPass)
	changeEnv := doGraphQL(
		t,
		baseURL+"/graphql",
		freshToken,
		`mutation Change($cur: String!, $next: String!) {
			auth { changePassword(currentPassword: $cur, newPassword: $next) }
		}`,
		map[string]any{
			"cur":  integrationAdminPass,
			"next": "NewPassword456!",
		},
	)
	require.Empty(t, changeEnv.Errors)

	afterChangeEnv := doGraphQL(t, baseURL+"/graphql", freshToken, `query { auth { apiKeys { id } } }`, nil)
	require.NotEmpty(t, afterChangeEnv.Errors)
	assert.Contains(t, afterChangeEnv.Errors[0].Message, authRequiredErr)
}
