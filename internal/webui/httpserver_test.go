package webui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestApplyWithFS_BasePath(t *testing.T) {
	t.Parallel()

	gin.SetMode(gin.TestMode)

	mockFS := fstest.MapFS{
		"index.html": {
			Data: []byte(`<!doctype html><html><head><base href="/webui/"></head><body>ok</body></html>`),
		},
		"app.js": {
			Data: []byte(`console.log("hi");`),
		},
	}

	t.Run("root basePath serves index.html unchanged and redirects root", func(t *testing.T) {
		t.Parallel()

		engine := gin.New()
		applyWithFS(engine, mockFS, "")

		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusMovedPermanently, rec.Code)
		assert.Equal(t, "/webui/", rec.Header().Get("Location"))

		rec = httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/webui/", nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `<base href="/webui/">`)
	})

	t.Run("configured basePath rewrites base href for index and SPA fallback", func(t *testing.T) {
		t.Parallel()

		engine := gin.New()
		applyWithFS(engine, mockFS, "/bitmagnet")

		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusMovedPermanently, rec.Code)
		assert.Equal(t, "/bitmagnet/webui/", rec.Header().Get("Location"))

		rec = httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/webui/", nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
		assert.Contains(t, rec.Body.String(), `<base href="/bitmagnet/webui/">`)

		rec = httptest.NewRecorder()
		engine.ServeHTTP(
			rec,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/webui/torrents", nil),
		)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
		assert.Contains(t, rec.Body.String(), `<base href="/bitmagnet/webui/">`)

		rec = httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/webui/app.js", nil))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, `console.log("hi");`, rec.Body.String())
	})

	t.Run("self-closing base tag is rewritten for basePath", func(t *testing.T) {
		t.Parallel()

		rewritten := rewriteBaseHref(
			`<!doctype html><html><head><base href="/webui/" /></head></html>`,
			"/bitmagnet",
		)
		assert.Contains(t, rewritten, `<base href="/bitmagnet/webui/">`)
	})
}
