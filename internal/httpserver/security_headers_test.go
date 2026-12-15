package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	t.Run("sets default defensive headers without overwriting existing headers", func(t *testing.T) {
		t.Parallel()

		g := gin.New()
		g.Use(securityHeadersMiddleware())
		g.GET("/custom", func(c *gin.Context) {
			c.Header("X-Frame-Options", "DENY")
			c.Status(http.StatusNoContent)
		})
		g.GET("/default", func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		rec := httptest.NewRecorder()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/default", nil)
		require.NoError(t, err)
		g.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.Equal(t, "SAMEORIGIN", rec.Header().Get("X-Frame-Options"))
		assert.Equal(t, "strict-origin-when-cross-origin", rec.Header().Get("Referrer-Policy"))
		assert.Equal(t, "camera=(), microphone=(), geolocation=()", rec.Header().Get("Permissions-Policy"))

		recCustom := httptest.NewRecorder()
		reqCustom, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/custom", nil)
		require.NoError(t, err)
		g.ServeHTTP(recCustom, reqCustom)

		assert.Equal(t, http.StatusNoContent, recCustom.Code)
		assert.Equal(t, "DENY", recCustom.Header().Get("X-Frame-Options"))
		assert.Equal(t, "nosniff", recCustom.Header().Get("X-Content-Type-Options"))
	})

	t.Run("default config enables security headers", func(t *testing.T) {
		t.Parallel()

		cfg := NewDefaultConfig()
		assert.True(t, cfg.SecurityHeaders)
		assert.Equal(
			t,
			[]string{"Authorization", "Content-Type", "Accept", "X-Api-Key"},
			cfg.Cors.AllowedHeaders,
		)
	})
}
