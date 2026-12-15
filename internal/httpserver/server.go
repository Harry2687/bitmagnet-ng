package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver/ginzap"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/worker"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	Config      Config
	Options     []Option     `group:"http_server_options"`
	Middlewares []Middleware `group:"http_server_middleware"`
	Logger      *zap.Logger

	Shutdowner fx.Shutdowner `optional:"true"`
}

type Result struct {
	fx.Out
	Worker worker.Worker `group:"workers"`
}

func New(p Params) Result {
	var s *http.Server

	return Result{
		Worker: worker.NewWorker(
			"http_server",
			fx.Hook{
				OnStart: func(ctx context.Context) error {
					gin.SetMode(p.Config.GinMode)
					g := gin.New()
					g.ContextWithFallback = true
					if proxyErr := g.SetTrustedProxies(nil); proxyErr != nil {
						return proxyErr
					}

					ginLogger := p.Logger.Named("gin")
					g.Use(
						ginzap.Ginzap(ginLogger, time.RFC3339, true),
						ginzap.RecoveryWithZap(ginLogger, true),
					)
					if p.Config.SecurityHeaders {
						g.Use(securityHeadersMiddleware())
					}
					options, optionsErr := resolveOptions(p.Config.Options, p.Options)
					if optionsErr != nil {
						return optionsErr
					}
					// Apply CORS before auth middleware so unauthorized
					// responses keep CORS headers, then apply auth
					// middlewares before registering routes.
					for _, o := range options {
						if o.Key() == "cors" {
							if buildErr := o.Apply(g); buildErr != nil {
								return buildErr
							}
						}
					}
					for _, m := range p.Middlewares {
						if mwErr := m.Apply(g); mwErr != nil {
							return mwErr
						}
					}
					for _, o := range options {
						if o.Key() == "cors" {
							continue
						}
						if buildErr := o.Apply(g); buildErr != nil {
							return buildErr
						}
					}
					handler := wrapWithBasePath(
						p.Config.NormalizedBasePath(),
						g.Handler(),
					)
					s = &http.Server{
						Addr:              p.Config.LocalAddress,
						Handler:           handler,
						ReadHeaderTimeout: 10 * time.Second,
						IdleTimeout:       120 * time.Second,
						MaxHeaderBytes:    1 << 20,
					}
					ln, listenErr := (&net.ListenConfig{}).Listen(ctx, "tcp", s.Addr)
					if listenErr != nil {
						return listenErr
					}
					go (func() {
						serveErr := s.Serve(ln)
						if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
							p.Logger.Error(
								"http server stopped with error",
								zap.Error(serveErr),
							)
							if p.Shutdowner != nil {
								_ = p.Shutdowner.Shutdown(fx.ExitCode(1))
							}
						}
					})()
					return nil
				},
				OnStop: func(ctx context.Context) error {
					if s == nil {
						return nil
					}
					return s.Shutdown(ctx)
				},
			},
		),
	}
}

func resolveOptions(param []string, options []Option) ([]Option, error) {
	paramMap := make(map[string]struct{})
	excludeMap := make(map[string]struct{})

	for _, raw := range param {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}

		if strings.HasPrefix(p, "-") {
			excludeMap[strings.TrimPrefix(p, "-")] = struct{}{}
			continue
		}

		paramMap[p] = struct{}{}
	}

	enabledOptions := make([]Option, 0, len(options))

	foundMap := make(map[string]struct{}, len(options))
	for _, o := range options {
		if _, ok := foundMap[o.Key()]; ok {
			return nil, fmt.Errorf("duplicate http server option: '%s'", o.Key())
		}

		foundMap[o.Key()] = struct{}{}

		enabled := false

		if _, excluded := excludeMap[o.Key()]; !excluded {
			if _, ok := paramMap[o.Key()]; ok {
				enabled = true
			} else if _, ok := paramMap["*"]; ok {
				optIn, isOptIn := o.(OptInOption)
				if !isOptIn || !optIn.OptIn() {
					enabled = true
				}
			}
		}

		if enabled {
			enabledOptions = append(enabledOptions, o)
		}
	}

	for p := range paramMap {
		if _, ok := foundMap[p]; !ok && p != "*" {
			return nil, fmt.Errorf("unknown http server option: '%s'", p)
		}
	}

	for p := range excludeMap {
		if _, ok := foundMap[p]; !ok {
			return nil, fmt.Errorf("unknown http server option: '-%s'", p)
		}
	}

	sort.Slice(enabledOptions, func(i, j int) bool {
		return enabledOptions[i].Key() < enabledOptions[j].Key()
	})

	return enabledOptions, nil
}

type Option interface {
	Key() string
	Apply(engine *gin.Engine) error
}

// OptInOption marks an HTTP server option that is excluded from the "*" wildcard
// and must be explicitly requested in http_server.options (for example, ["*", "pprof"]).
type OptInOption interface {
	Option
	OptIn() bool
}

type Middleware interface {
	Apply(engine *gin.Engine) error
}

// wrapWithBasePath strips a configured URL prefix from incoming requests so bitmagnet works
// behind reverse proxies whether they preserve or strip the prefix before forwarding.
func wrapWithBasePath(basePath string, next http.Handler) http.Handler {
	if basePath == "" {
		return next
	}

	webuiTarget := basePath + "/webui/"
	prefixWithSlash := basePath + "/"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		if path == basePath || path == prefixWithSlash || path == "/" {
			http.Redirect(w, r, redirectWithQuery(webuiTarget, r.URL.RawQuery), http.StatusMovedPermanently)
			return
		}

		if strings.HasPrefix(path, prefixWithSlash) {
			stripped := strings.TrimPrefix(path, basePath)
			if stripped == "/webui" {
				target := redirectWithQuery(webuiTarget, r.URL.RawQuery)
				http.Redirect(w, r, target, http.StatusMovedPermanently)

				return
			}

			r2 := r.Clone(r.Context())
			r2.URL.Path = stripped

			if r2.URL.RawPath != "" {
				if strings.HasPrefix(r2.URL.RawPath, prefixWithSlash) {
					r2.URL.RawPath = strings.TrimPrefix(r2.URL.RawPath, basePath)
				} else {
					r2.URL.RawPath = ""
				}
			}

			next.ServeHTTP(w, r2)

			return
		}

		if path == "/webui" {
			http.Redirect(w, r, redirectWithQuery(webuiTarget, r.URL.RawQuery), http.StatusMovedPermanently)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func redirectWithQuery(target, rawQuery string) string {
	if rawQuery == "" {
		return target
	}

	return target + "?" + rawQuery
}
