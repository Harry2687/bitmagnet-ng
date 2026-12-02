package httpserver

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-io/bitmagnet/internal/savedsearch"
	"github.com/bitmagnet-io/bitmagnet/internal/torznab/adapter"
	"github.com/gin-gonic/gin"
)

type handler struct {
	service savedsearch.Service
}

func (h handler) handleFeed(ctx *gin.Context) {
	slug := strings.TrimSuffix(strings.TrimSpace(ctx.Param("slug")), ".xml")
	if slug == "" {
		ctx.String(http.StatusNotFound, "feed not found\n")
		return
	}

	var limitOverride *uint

	if rawLimit := strings.TrimSpace(ctx.Query("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			ctx.String(http.StatusBadRequest, "invalid limit parameter\n")
			return
		}

		u := uint(parsed)
		limitOverride = &u
	}

	saved, result, err := h.service.ExecuteFeed(ctx, slug, limitOverride)
	if err != nil {
		if errors.Is(err, savedsearch.ErrNotFound) {
			ctx.String(http.StatusNotFound, "feed not found\n")
			return
		}

		_ = ctx.AbortWithError(http.StatusInternalServerError, err)
		_, _ = ctx.Writer.WriteString("failed to generate feed\n")

		return
	}

	feedResult := adapter.TorrentContentResultToFeedResult(
		fmt.Sprintf("bitmagnet - %s", saved.Name),
		fmt.Sprintf("Custom saved search feed: %s", saved.Name),
		buildRequestURL(ctx),
		time.Now().UTC(),
		result,
	)

	body, xmlErr := feedResult.XML()
	if xmlErr != nil {
		_ = ctx.AbortWithError(http.StatusInternalServerError, xmlErr)
		_, _ = ctx.Writer.WriteString("failed to encode feed xml\n")

		return
	}

	ctx.Status(http.StatusOK)
	ctx.Header("Content-Type", "application/rss+xml; charset=utf-8")
	_, _ = ctx.Writer.Write(body)
}

func buildRequestURL(ctx *gin.Context) string {
	scheme := "http"

	if proto := ctx.GetHeader("X-Forwarded-Proto"); proto != "" {
		scheme = strings.TrimSpace(strings.Split(proto, ",")[0])
	} else if ctx.Request.TLS != nil {
		scheme = "https"
	}

	host := ctx.Request.Host
	if host == "" {
		return ctx.Request.URL.RequestURI()
	}

	return fmt.Sprintf("%s://%s%s", scheme, host, ctx.Request.URL.RequestURI())
}
