package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab/adapter"
	"github.com/gin-gonic/gin"
)

const savedSearchFeedTimeout = 30 * time.Second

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

	feedCtx, cancel := context.WithTimeout(ctx.Request.Context(), savedSearchFeedTimeout)
	defer cancel()

	saved, result, err := h.service.ExecuteFeed(feedCtx, slug, limitOverride)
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
	if ctx.Request.TLS != nil {
		scheme = "https"
	}

	if proto := ctx.GetHeader("X-Forwarded-Proto"); proto != "" {
		candidate := strings.ToLower(strings.TrimSpace(strings.Split(proto, ",")[0]))
		if candidate == "http" || candidate == "https" {
			scheme = candidate
		}
	}

	sanitizedURL := *ctx.Request.URL
	if rawQuery := sanitizedURL.Query(); len(rawQuery) > 0 {
		for k := range rawQuery {
			switch strings.ToLower(k) {
			case "apikey", "api_key", "token":
				rawQuery.Del(k)
			}
		}

		sanitizedURL.RawQuery = rawQuery.Encode()
	}

	host := ctx.Request.Host
	if host == "" {
		return sanitizedURL.RequestURI()
	}

	return fmt.Sprintf("%s://%s%s", scheme, host, sanitizedURL.RequestURI())
}
