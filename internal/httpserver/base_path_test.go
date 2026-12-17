package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeBasePath(t *testing.T) {
	t.Parallel()

	cases := []struct {
		input    string
		expected string
	}{
		{input: "", expected: ""},
		{input: "   ", expected: ""},
		{input: "/", expected: ""},
		{input: "///", expected: ""},
		{input: "bitmagnet", expected: "/bitmagnet"},
		{input: "/bitmagnet", expected: "/bitmagnet"},
		{input: "/bitmagnet/", expected: "/bitmagnet"},
		{input: " /apps/bitmagnet/// ", expected: "/apps/bitmagnet"},
	}

	for _, tc := range cases {
		assert.Equal(t, tc.expected, NormalizeBasePath(tc.input))
	}
}

func newCaptureHandler(basePath string) (*string, http.Handler) {
	var seenPath string

	backend := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path

		w.WriteHeader(http.StatusOK)
	})

	return &seenPath, wrapWithBasePath(basePath, backend)
}

func TestWrapWithBasePath(t *testing.T) {
	t.Parallel()

	t.Run("redirects base path without trailing slash to prefixed webui", func(t *testing.T) {
		t.Parallel()

		seenPath, h := newCaptureHandler("/bitmagnet")
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/bitmagnet", nil)

		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusMovedPermanently, rec.Code)
		assert.Equal(t, "/bitmagnet/webui/", rec.Header().Get("Location"))
		assert.Empty(t, *seenPath)
	})

	t.Run("redirects base path with trailing slash and root to prefixed webui", func(t *testing.T) {
		t.Parallel()

		for _, path := range []string{"/bitmagnet/", "/"} {
			seenPath, h := newCaptureHandler("/bitmagnet")
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)

			h.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusMovedPermanently, rec.Code)
			assert.Equal(t, "/bitmagnet/webui/", rec.Header().Get("Location"))
			assert.Empty(t, *seenPath)
		}
	})

	t.Run("redirects webui without trailing slash preserving query", func(t *testing.T) {
		t.Parallel()

		for _, path := range []string{"/bitmagnet/webui?query=test", "/webui?query=test"} {
			seenPath, h := newCaptureHandler("/bitmagnet")
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)

			h.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusMovedPermanently, rec.Code)
			assert.Equal(t, "/bitmagnet/webui/?query=test", rec.Header().Get("Location"))
			assert.Empty(t, *seenPath)
		}
	})

	t.Run("strips prefix for api and webui sub-paths", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			reqPath  string
			expected string
		}{
			{reqPath: "/bitmagnet/graphql", expected: "/graphql"},
			{reqPath: "/bitmagnet/torznab/api?t=caps", expected: "/torznab/api"},
			{reqPath: "/bitmagnet/webui/torrents", expected: "/webui/torrents"},
			{reqPath: "/bitmagnet/status", expected: "/status"},
		}

		for _, tc := range cases {
			seenPath, h := newCaptureHandler("/bitmagnet")
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.reqPath, nil)

			h.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, tc.expected, *seenPath)
		}
	})

	t.Run("supports proxies that already stripped the prefix", func(t *testing.T) {
		t.Parallel()

		seenPath, h := newCaptureHandler("/bitmagnet")
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/graphql", nil)

		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "/graphql", *seenPath)
	})

	t.Run("does not strip partial sibling prefix", func(t *testing.T) {
		t.Parallel()

		seenPath, h := newCaptureHandler("/bitmagnet")
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/bitmagnet2/graphql", nil)

		h.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "/bitmagnet2/graphql", *seenPath)
	})
}
