package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAuthService struct {
	cfg      auth.Config
	authFn   func(ctx context.Context, req auth.Request) (auth.Identity, error)
	revokeFn func(ctx context.Context, rawToken string) error
}

func (s *stubAuthService) Config() auth.Config { return s.cfg }

func (*stubAuthService) Status(context.Context) (auth.Status, error) {
	return auth.Status{}, nil
}

func (*stubAuthService) EnsureInitialAdmin(context.Context) error { return nil }

func (*stubAuthService) SetupInitialAdmin(context.Context, string, string) (auth.User, string, error) {
	return auth.User{}, "", nil
}

func (*stubAuthService) Login(context.Context, string, string) (auth.User, string, error) {
	return auth.User{}, "", nil
}

func (s *stubAuthService) RevokeToken(ctx context.Context, rawToken string) error {
	if s.revokeFn != nil {
		return s.revokeFn(ctx, rawToken)
	}

	return nil
}

func (s *stubAuthService) Authenticate(ctx context.Context, req auth.Request) (auth.Identity, error) {
	return s.authFn(ctx, req)
}

func (*stubAuthService) ListUsers(context.Context) ([]auth.User, error) { return nil, nil }

func (*stubAuthService) GetUser(context.Context, string) (auth.User, error) { return auth.User{}, nil }

func (*stubAuthService) GetUserByUsername(context.Context, string) (auth.User, error) {
	return auth.User{}, nil
}

func (*stubAuthService) CreateUser(context.Context, auth.CreateUserInput) (auth.User, error) {
	return auth.User{}, nil
}

func (*stubAuthService) UpdateUser(context.Context, auth.UpdateUserInput) (auth.User, error) {
	return auth.User{}, nil
}

func (*stubAuthService) DeleteUser(context.Context, string) error { return nil }

func (*stubAuthService) ChangePassword(context.Context, string, string, string) error { return nil }

func (*stubAuthService) SetPasswordByUsername(context.Context, string, string) error { return nil }

func (*stubAuthService) ListAPIKeys(context.Context, string, bool) ([]auth.APIKey, error) {
	return nil, nil
}

func (*stubAuthService) CreateAPIKey(
	context.Context,
	auth.Identity,
	auth.CreateAPIKeyInput,
) (auth.CreateAPIKeyResult, error) {
	return auth.CreateAPIKeyResult{}, nil
}

func (*stubAuthService) DeleteAPIKey(context.Context, auth.Identity, string) error { return nil }

func setupRouter(svc auth.Service) *gin.Engine {
	g := gin.New()
	g.Use(auth.GinMiddleware(svc))

	okHandler := func(c *gin.Context) {
		id, _ := auth.FromContext(c.Request.Context())
		c.String(http.StatusOK, id.Role.String())
	}

	g.GET("/status", okHandler)
	g.GET("/webui/main.js", okHandler)
	g.GET("/torznab/api", okHandler)
	g.GET("/feeds/movies", okHandler)
	g.POST("/import", okHandler)
	g.GET("/metrics", okHandler)
	g.POST("/graphql", okHandler)
	g.POST("/auth/logout", auth.LogoutHandler(svc))

	return g
}

func TestGinMiddleware(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("allows all routes when auth is disabled", func(t *testing.T) {
		t.Parallel()

		g := setupRouter(&stubAuthService{
			cfg: auth.Config{Enabled: false},
			authFn: func(context.Context, auth.Request) (auth.Identity, error) {
				return auth.Identity{Authenticated: true, Role: auth.RoleAdmin}, nil
			},
		})

		for _, path := range []string{"/torznab/api", "/feeds/movies", "/metrics"} {
			rec := httptest.NewRecorder()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			require.NoError(t, err)

			g.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
		}
	})

	t.Run("enforces unauthenticated, read_only, and admin boundaries when enabled", func(t *testing.T) {
		t.Parallel()

		var gotReq auth.Request

		g := setupRouter(&stubAuthService{
			cfg: auth.Config{Enabled: true},
			authFn: func(_ context.Context, req auth.Request) (auth.Identity, error) {
				gotReq = req

				switch req.APIKey {
				case "ro-key":
					return auth.Identity{
						Authenticated: true,
						Username:      "reader",
						Role:          auth.RoleReadOnly,
					}, nil
				case "admin-key":
					return auth.Identity{
						Authenticated: true,
						Username:      "admin",
						Role:          auth.RoleAdmin,
					}, nil
				default:
					return auth.Identity{
						Authenticated: false,
						Role:          auth.RoleAnonymous,
					}, nil
				}
			},
		})

		// Public /status works unauthenticated.
		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/status", nil)
		require.NoError(t, err)
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		// Static /webui/* assets bypass auth DB lookups.
		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, "/webui/main.js", nil)
		require.NoError(t, err)
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		// Unauthenticated /torznab returns 401 XML error 100.
		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, "/torznab/api?t=caps", nil)
		require.NoError(t, err)
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Body.String(), `<error code="100"`)

		// Unauthenticated /feeds returns 401.
		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, "/feeds/movies", nil)
		require.NoError(t, err)
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		// read_only API key via ?apikey= can read /torznab and /feeds, but gets 403 on /metrics and /import.
		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, "/feeds/movies?apikey=ro-key", nil)
		require.NoError(t, err)
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "ro-key", gotReq.APIKey)

		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil)
		require.NoError(t, err)
		req.Header.Set("X-Api-Key", "ro-key")
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)

		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodPost, "/import", nil)
		require.NoError(t, err)
		req.Header.Set("X-Api-Key", "admin-key")
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		// Spoofed forwarding headers must not override the TCP peer RemoteAddr.
		rec = httptest.NewRecorder()
		req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, "/feeds/movies", nil)
		require.NoError(t, err)

		req.RemoteAddr = "203.0.113.50:12345"
		req.Header.Set("X-Forwarded-For", "127.0.0.1")
		req.Header.Set("Remote-User", "alice")
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "203.0.113.50:12345", gotReq.RemoteAddr)
	})

	t.Run("logout handler revokes presented bearer token idempotently", func(t *testing.T) {
		t.Parallel()

		var revoked []string

		g := setupRouter(&stubAuthService{
			cfg: auth.Config{Enabled: true},
			authFn: func(context.Context, auth.Request) (auth.Identity, error) {
				return auth.Identity{Authenticated: true, Role: auth.RoleReadOnly}, nil
			},
			revokeFn: func(_ context.Context, rawToken string) error {
				revoked = append(revoked, rawToken)
				return nil
			},
		})

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "/auth/logout", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer header.payload.sig")
		g.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, []string{"header.payload.sig"}, revoked)

		recEmpty := httptest.NewRecorder()
		reqEmpty, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "/auth/logout", nil)
		require.NoError(t, err)
		g.ServeHTTP(recEmpty, reqEmpty)
		assert.Equal(t, http.StatusNoContent, recEmpty.Code)
		assert.Len(t, revoked, 1)
	})
}
