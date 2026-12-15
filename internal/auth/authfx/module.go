package authfx

import (
	"context"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/config/configfx"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"auth",
		configfx.NewConfigModule[auth.Config]("auth", auth.NewDefaultConfig()),
		fx.Provide(
			func(cfg auth.Config, lazyDao lazy.Lazy[*dao.Query]) lazy.Lazy[auth.Service] {
				return lazy.New[auth.Service](func() (auth.Service, error) {
					if err := auth.ValidateConfig(cfg); err != nil {
						return nil, err
					}

					q, err := lazyDao.Get()
					if err != nil {
						return nil, err
					}

					return auth.NewService(cfg, q), nil
				})
			},
			fx.Annotate(
				func(lazyAuth lazy.Lazy[auth.Service]) httpserver.Middleware {
					return authMiddleware{lazyAuth: lazyAuth}
				},
				fx.ResultTags(`group:"http_server_middleware"`),
			),
		),
	)
}

type authMiddleware struct {
	lazyAuth lazy.Lazy[auth.Service]
}

func (m authMiddleware) Apply(g *gin.Engine) error {
	svc, err := m.lazyAuth.Get()
	if err != nil {
		return err
	}

	if initErr := svc.EnsureInitialAdmin(context.Background()); initErr != nil {
		return initErr
	}

	g.Use(auth.GinMiddleware(svc))
	g.POST("/auth/logout", auth.LogoutHandler(svc))

	return nil
}
