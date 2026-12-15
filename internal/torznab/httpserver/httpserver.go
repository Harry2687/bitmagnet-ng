package httpserver

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/torznab"
	"github.com/gin-gonic/gin"
)

func New(
	lazyClient lazy.Lazy[torznab.Client],
	config torznab.Config,
	httpConfig httpserver.Config,
) httpserver.Option {
	return builder{
		lazyClient: lazyClient,
		config:     config,
		basePath:   httpConfig.NormalizedBasePath(),
	}
}

type builder struct {
	lazyClient lazy.Lazy[torznab.Client]
	config     torznab.Config
	basePath   string
}

func (builder) Key() string {
	return "torznab"
}

func (b builder) Apply(e *gin.Engine) error {
	client, err := b.lazyClient.Get()
	if err != nil {
		return err
	}

	h := handler{
		config:   b.config,
		client:   client,
		basePath: b.basePath,
	}
	e.GET("/torznab/*any", h.handleRequest)

	return nil
}
