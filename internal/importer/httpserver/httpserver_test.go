package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type stubImporter struct {
	mu    sync.Mutex
	items []importer.Item
}

func (s *stubImporter) New(_ context.Context, _ importer.Info) importer.ActiveImport {
	return &stubActiveImport{parent: s}
}

type stubActiveImport struct {
	parent *stubImporter
	mu     sync.Mutex
	stats  importer.ImportStats
	closed bool
}

func (a *stubActiveImport) Import(items ...importer.Item) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.parent.mu.Lock()
	a.parent.items = append(a.parent.items, items...)
	a.parent.mu.Unlock()

	for _, it := range items {
		a.stats.ImportedItems++
		if it.FetchMetadata && len(it.Files) == 0 {
			a.stats.MetadataPending++
		}
	}

	return nil
}

func (*stubActiveImport) Drain() {}

func (a *stubActiveImport) Closed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.closed
}

func (a *stubActiveImport) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.closed = true

	return nil
}

func (*stubActiveImport) Err() error { return nil }

func (a *stubActiveImport) Stats() importer.ImportStats {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.stats
}

func setupImportTestRouter(t *testing.T) (*gin.Engine, *stubImporter, *importer.MemoryBatchStore) {
	t.Helper()

	gin.SetMode(gin.TestMode)

	stub := &stubImporter{}
	store := importer.NewMemoryBatchStore()
	engine := gin.New()

	b := builder{
		importer:   lazy.New(func() (importer.Importer, error) { return stub, nil }),
		batchStore: lazy.New(func() (importer.BatchStore, error) { return store, nil }),
		logger:     zap.NewNop().Sugar(),
	}

	require.NoError(t, b.Apply(engine))

	return engine, stub, store
}

func TestImportHTTP_SyncAndAsyncEndpoints(t *testing.T) {
	t.Parallel()

	t.Run("synchronous NDJSON import remains compatible", func(t *testing.T) {
		t.Parallel()

		engine, stub, _ := setupImportTestRouter(t)
		body := `{"source":"manual","infoHash":"0123456789abcdef0123456789abcdef01234567","name":"Movie.2024"}` + "\n"

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/import",
			bytes.NewBufferString(body),
		)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "1 items imported")
		assert.Len(t, stub.items, 1)
	})

	t.Run("async import returns 202 and GET /import/:id reports completion", func(t *testing.T) {
		t.Parallel()

		engine, _, _ := setupImportTestRouter(t)
		line2 := `{"source":"rss","infoHash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",` +
			`"name":"Movie.2024","tags":["1080p"]}` + "\n"
		body := `{"source":"rss","infoHash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","fetchMetadata":true}` + "\n" +
			line2 +
			`{"source":"rss","name":"MissingHash"}` + "\n"

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/import?async=true",
			bytes.NewBufferString(body),
		)
		req.Header.Set(ImportIDHeader, "batch-test-1")

		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		require.Equal(t, http.StatusAccepted, rec.Code)

		var accepted struct {
			ImportID  string `json:"importId"`
			Status    string `json:"status"`
			StatusURL string `json:"statusUrl"`
		}

		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &accepted))
		assert.Equal(t, "batch-test-1", accepted.ImportID)
		assert.Equal(t, importer.BatchStatusRunning, accepted.Status)
		assert.Equal(t, "/import/batch-test-1", accepted.StatusURL)

		var finalRec importer.BatchRecord

		require.Eventually(t, func() bool {
			statusReq := httptest.NewRequestWithContext(
				context.Background(),
				http.MethodGet,
				accepted.StatusURL,
				nil,
			)
			statusRec := httptest.NewRecorder()
			engine.ServeHTTP(statusRec, statusReq)

			if statusRec.Code != http.StatusOK {
				return false
			}

			if err := json.Unmarshal(statusRec.Body.Bytes(), &finalRec); err != nil {
				return false
			}

			return finalRec.Status == importer.BatchStatusCompleted
		}, 2*time.Second, 20*time.Millisecond)

		assert.Equal(t, 3, finalRec.TotalItems)
		assert.Equal(t, 2, finalRec.ImportedItems)
		assert.Equal(t, 1, finalRec.FailedItems)
		assert.Equal(t, 1, finalRec.MetadataPending)
		assert.Len(t, finalRec.Errors, 1)

		missingReq := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/import/does-not-exist",
			nil,
		)
		missingRec := httptest.NewRecorder()
		engine.ServeHTTP(missingRec, missingReq)
		assert.Equal(t, http.StatusNotFound, missingRec.Code)
	})
}
