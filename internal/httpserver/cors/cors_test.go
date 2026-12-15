package cors_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver/cors"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestCorsMiddlewareDefaults(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	res := cors.New(cors.Params{
		Config: httpserver.NewDefaultConfig(),
		Logger: zap.NewNop().Sugar(),
	})

	g := gin.New()
	require.NoError(t, res.Option.Apply(g))
	g.POST("/graphql", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	t.Run("allows default API headers on preflight without credentials", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, "/graphql", nil)
		require.NoError(t, err)
		req.Header.Set("Origin", "https://example.com")
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "authorization, content-type, x-api-key")

		g.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
	})

	t.Run("rejects disallowed preflight headers", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, "/graphql", nil)
		require.NoError(t, err)
		req.Header.Set("Origin", "https://example.com")
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "X-Custom-Disallowed")

		g.ServeHTTP(rec, req)

		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})
}
