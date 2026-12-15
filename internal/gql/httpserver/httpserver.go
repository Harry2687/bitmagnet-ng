package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/gin-gonic/gin"
	"github.com/vektah/gqlparser/v2/ast"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	HTTPServerConfig httpserver.Config
	Schema           lazy.Lazy[graphql.ExecutableSchema]
	Logger           *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Option httpserver.Option `group:"http_server_options"`
}

func New(p Params) Result {
	return Result{
		Option: &builder{
			basePath: p.HTTPServerConfig.NormalizedBasePath(),
			schema:   p.Schema,
		},
	}
}

type builder struct {
	basePath string
	schema   lazy.Lazy[graphql.ExecutableSchema]
}

func (builder) Key() string {
	return "graphql"
}

const (
	maxGraphQLBodyBytes  int64 = 2 << 20
	graphqlQueryTimeout        = time.Minute
	graphqlComplexityCap       = 2000
)

func (b builder) Apply(e *gin.Engine) error {
	schema, err := b.schema.Get()
	if err != nil {
		return err
	}

	gql := newServer(schema)

	e.POST("/graphql", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxGraphQLBodyBytes)

		ctx, cancel := context.WithTimeout(c.Request.Context(), graphqlQueryTimeout)
		defer cancel()

		gql.ServeHTTP(c.Writer, c.Request.WithContext(ctx))
	})

	pg := playground.Handler("GraphQL playground", b.basePath+"/graphql")

	e.GET("/graphql", func(c *gin.Context) {
		pg.ServeHTTP(c.Writer, c.Request)
	})

	return nil
}

func newServer(es graphql.ExecutableSchema) *handler.Server {
	srv := handler.New(es)

	srv.AddTransport(transport.Websocket{
		KeepAlivePingInterval: 10 * time.Second,
	})
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})
	srv.AddTransport(transport.MultipartForm{})

	srv.SetQueryCache(lru.New[*ast.QueryDocument](1000))

	srv.Use(extension.Introspection{})
	srv.Use(extension.FixedComplexityLimit(graphqlComplexityCap))
	srv.Use(extension.AutomaticPersistedQuery{
		Cache: lru.New[string](100),
	})

	return srv
}
