package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/importer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

const (
	ImportIDHeader      = "X-Import-Id"
	maxAsyncBodyBytes   = 50 * 1024 * 1024
	asyncImportTimeout  = 15 * time.Minute
	maxBatchErrorDetail = 50
	jsonErrorKey        = "error"
)

type Params struct {
	fx.In
	Importer   lazy.Lazy[importer.Importer]
	BatchStore lazy.Lazy[importer.BatchStore] `optional:"true"`
	Logger     *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Option httpserver.Option `group:"http_server_options"`
}

func New(p Params) Result {
	return Result{
		Option: &builder{
			importer:   p.Importer,
			batchStore: p.BatchStore,
			logger:     p.Logger.Named("importer"),
		},
	}
}

type builder struct {
	importer   lazy.Lazy[importer.Importer]
	batchStore lazy.Lazy[importer.BatchStore]
	logger     *zap.SugaredLogger
}

func (builder) Key() string {
	return "import"
}

func (b builder) Apply(e *gin.Engine) error {
	i, err := b.importer.Get()
	if err != nil {
		return err
	}

	var store importer.BatchStore

	if b.batchStore != nil {
		s, storeErr := b.batchStore.Get()
		if storeErr != nil {
			return storeErr
		}

		store = s
	}

	e.POST("/import", func(ctx *gin.Context) {
		if strings.EqualFold(ctx.Query("async"), "true") || ctx.Query("async") == "1" {
			b.handleAsync(ctx, i, store)
			return
		}

		b.handleSync(ctx, i)
	})

	e.GET("/import/:id", func(ctx *gin.Context) {
		b.handleStatus(ctx, store)
	})

	return nil
}

func generateImportID(headerVal string) string {
	if trimmed := strings.TrimSpace(headerVal); trimmed != "" {
		return trimmed
	}

	var buf [8]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}

	return strconv.FormatInt(time.Now().UnixNano(), 10)
}

func (b builder) handleSync(ctx *gin.Context, i importer.Importer) {
	importID := generateImportID(ctx.Request.Header.Get(ImportIDHeader))

	ai := i.New(ctx, importer.Info{
		ID: importID,
	})

	count := 0
	writeCount := func() {
		_, _ = fmt.Fprintf(ctx.Writer, "%d items imported\n", count)
	}

	addItem := func(item importer.Item) error {
		if err := item.NormalizeAndValidate(); err != nil {
			b.logger.Errorw("invalid import item", "error", err)
			ctx.Status(http.StatusBadRequest)
			_, _ = ctx.Writer.WriteString(err.Error())

			return err
		}

		if err := ai.Import(item); err != nil {
			b.logger.Errorw("error importing item", "error", err)
			ctx.Status(http.StatusBadRequest)
			_, _ = ctx.Writer.WriteString(err.Error())

			return err
		}

		count++
		if count%1_000 == 0 {
			writeCount()

			if count%10_000 == 0 {
				ctx.Writer.Flush()
			}
		}

		return nil
	}

	if err := streamDecodeItems(ctx.Request.Body, addItem); err != nil {
		_ = ai.Close()

		b.logger.Errorw("error decoding import stream", "error", err)

		if !ctx.Writer.Written() {
			ctx.Status(http.StatusBadRequest)
			_, _ = ctx.Writer.WriteString(err.Error())
		}

		return
	}

	ai.Drain()

	if err := ai.Close(); err != nil {
		b.logger.Errorw("error closing import", "error", err)
		ctx.Status(http.StatusBadRequest)
		_, _ = ctx.Writer.WriteString(err.Error())

		return
	}

	ctx.Status(http.StatusOK)
	writeCount()

	_, _ = ctx.Writer.WriteString("import complete\n")
}

func (b builder) handleAsync(ctx *gin.Context, i importer.Importer, store importer.BatchStore) {
	if store == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{jsonErrorKey: "async import batch store unavailable"})
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(ctx.Request.Body, maxAsyncBodyBytes+1))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{jsonErrorKey: err.Error()})
		return
	}

	if int64(len(rawBody)) > maxAsyncBodyBytes {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{jsonErrorKey: "import payload exceeds maximum size"})
		return
	}

	importID := generateImportID(ctx.Request.Header.Get(ImportIDHeader))
	now := time.Now().UTC()

	initial := importer.BatchRecord{
		ID:        importID,
		Status:    importer.BatchStatusRunning,
		Errors:    []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}

	if createErr := store.Create(ctx.Request.Context(), initial); createErr != nil {
		b.logger.Errorw("failed to create import batch record", "importId", importID, "error", createErr)
		ctx.JSON(http.StatusInternalServerError, gin.H{jsonErrorKey: "failed to initialize import batch"})

		return
	}

	bgCtx := context.WithoutCancel(ctx.Request.Context())

	go b.runAsyncBatch(bgCtx, i, store, importID, rawBody, now)

	ctx.JSON(http.StatusAccepted, gin.H{
		"importId":  importID,
		"status":    importer.BatchStatusRunning,
		"statusUrl": "/import/" + importID,
	})
}

func (b builder) runAsyncBatch(
	baseCtx context.Context,
	i importer.Importer,
	store importer.BatchStore,
	importID string,
	rawBody []byte,
	createdAt time.Time,
) {
	runCtx, cancel := context.WithTimeout(baseCtx, asyncImportTimeout)
	defer cancel()

	ai := i.New(runCtx, importer.Info{ID: importID})

	totalItems := 0
	parseFailed := 0
	errMsgs := make([]string, 0)

	appendErr := func(msg string) {
		if len(errMsgs) < maxBatchErrorDetail {
			errMsgs = append(errMsgs, msg)
		}
	}

	decodeErr := streamDecodeItems(bytes.NewReader(rawBody), func(item importer.Item) error {
		totalItems++

		if valErr := item.NormalizeAndValidate(); valErr != nil {
			parseFailed++

			appendErr(fmt.Sprintf("item %d: %s", totalItems, valErr.Error()))

			return nil
		}

		if impErr := ai.Import(item); impErr != nil {
			parseFailed++

			appendErr(fmt.Sprintf("item %d: %s", totalItems, impErr.Error()))
		}

		return nil
	})
	if decodeErr != nil {
		appendErr(decodeErr.Error())
	}

	ai.Drain()

	closeErr := ai.Close()
	if closeErr != nil {
		appendErr(closeErr.Error())
	}

	stats := ai.Stats()
	completedAt := time.Now().UTC()

	status := importer.BatchStatusCompleted
	if stats.ImportedItems == 0 && (parseFailed > 0 || stats.FailedItems > 0 || decodeErr != nil) {
		status = importer.BatchStatusFailed
	}

	record := importer.BatchRecord{
		ID:              importID,
		Status:          status,
		TotalItems:      totalItems,
		ImportedItems:   stats.ImportedItems,
		FailedItems:     parseFailed + stats.FailedItems,
		MetadataPending: stats.MetadataPending,
		Errors:          errMsgs,
		CreatedAt:       createdAt,
		UpdatedAt:       completedAt,
		CompletedAt:     &completedAt,
	}

	if updateErr := store.Update(runCtx, record); updateErr != nil {
		b.logger.Errorw("failed to update async import batch", "importId", importID, "error", updateErr)
	}
}

func (b builder) handleStatus(ctx *gin.Context, store importer.BatchStore) {
	if store == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{jsonErrorKey: "import batch store unavailable"})
		return
	}

	id := strings.TrimSpace(ctx.Param("id"))
	if id == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{jsonErrorKey: "missing import id"})
		return
	}

	rec, err := store.Get(ctx.Request.Context(), id)
	if err != nil {
		if errors.Is(err, importer.ErrBatchNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{jsonErrorKey: "import batch not found"})
			return
		}

		b.logger.Errorw("failed to fetch import batch", "importId", id, "error", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{jsonErrorKey: "failed to load import batch"})

		return
	}

	ctx.JSON(http.StatusOK, rec)
}

func streamDecodeItems(r io.Reader, onItem func(importer.Item) error) error {
	br := bufio.NewReaderSize(r, 64*1024)

	firstByte, err := peekFirstNonSpace(br)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}

		return err
	}

	if firstByte == '[' {
		dec := json.NewDecoder(br)

		tok, tokErr := dec.Token()
		if tokErr != nil {
			return tokErr
		}

		if delim, ok := tok.(json.Delim); !ok || delim != '[' {
			return errors.New("expected JSON array")
		}

		for dec.More() {
			var item importer.Item
			//nolint:musttag
			if decErr := dec.Decode(&item); decErr != nil {
				return decErr
			}

			if cbErr := onItem(item); cbErr != nil {
				return cbErr
			}
		}

		_, err = dec.Token()

		return err
	}

	for {
		line, readErr := br.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)

		if len(trimmed) > 0 {
			var item importer.Item
			//nolint:musttag
			if unmarshalErr := json.Unmarshal(trimmed, &item); unmarshalErr != nil {
				return unmarshalErr
			}

			if cbErr := onItem(item); cbErr != nil {
				return cbErr
			}
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}

			return readErr
		}
	}
}

func peekFirstNonSpace(br *bufio.Reader) (byte, error) {
	for {
		b, err := br.ReadByte()
		if err != nil {
			return 0, err
		}

		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		default:
			if unreadErr := br.UnreadByte(); unreadErr != nil {
				return 0, unreadErr
			}

			return b, nil
		}
	}
}
