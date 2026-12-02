package httpserver

import (
	"github.com/bitmagnet-io/bitmagnet/internal/httpserver"
	"github.com/bitmagnet-io/bitmagnet/internal/lazy"
	"github.com/bitmagnet-io/bitmagnet/internal/savedsearch"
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
