package httpserver

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/savedsearch"
	"github.com/gin-gonic/gin"
)

func New(lazyService lazy.Lazy[savedsearch.Service]) httpserver.Option {
	return builder{
		lazyService: lazyService,
	}
}

type builder struct {
	lazyService lazy.Lazy[savedsearch.Service]
}

func (builder) Key() string {
	return "feeds"
}

func (b builder) Apply(e *gin.Engine) error {
	svc, err := b.lazyService.Get()
	if err != nil {
		return err
	}

	h := handler{
		service: svc,
	}
	e.GET("/feeds/:slug", h.handleFeed)

	return nil
}
