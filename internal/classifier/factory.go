package classifier

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/external"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/llm"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/search"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/matchlab"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/omdb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/theporndb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
	"go.uber.org/fx"
)

type Params struct {
	fx.In
	Config             Config
	TmdbConfig         tmdb.Config
	OmdbConfig         omdb.Config
	ThePornDBConfig    theporndb.Config
	MatchLabConfig     matchlab.Config
	ExternalHTTPClient *http.Client `name:"classifier_external_http_client" optional:"true"`
	Search             lazy.Lazy[search.Search]
	TmdbClient         lazy.Lazy[tmdb.Client]
	OmdbClient         lazy.Lazy[omdb.Client]
	ThePornDBClient    lazy.Lazy[theporndb.Client]
	MatchLabClient     lazy.Lazy[matchlab.Client]
}

type Result struct {
	fx.Out
	Compiler lazy.Lazy[Compiler]
	Source   lazy.Lazy[Source]
	Runner   lazy.Lazy[Runner]
}

func New(params Params) Result {
	lc := lazy.New(func() (Compiler, error) {
		s, err := params.Search.Get()
		if err != nil {
			return nil, err
		}

		tmdbClient, err := params.TmdbClient.Get()
		if err != nil {
			return nil, err
		}

		var tmdbLanguage model.NullString
		if lang := strings.TrimSpace(params.TmdbConfig.Language); lang != "" {
			tmdbLanguage = model.NewNullString(lang)
		}

		var externalRegistry *external.Registry
		if params.Config.External.HasEnabledProviders() {
			externalRegistry, err = external.NewRegistry(params.Config.External, params.ExternalHTTPClient)
			if err != nil {
				return nil, fmt.Errorf("configure external classifiers: %w", err)
			}
		}

		var llmClassifier llm.Classifier
		if params.Config.LLM.Enabled {
			llmClassifier = llm.NewClient(params.Config.LLM, nil)
		}

		var omdbClient omdb.Client
		if params.OmdbConfig.IsConfigured() {
			omdbClient, err = params.OmdbClient.Get()
			if err != nil {
				return nil, err
			}
		}

		var theporndbClient theporndb.Client
		if params.ThePornDBConfig.IsConfigured() {
			theporndbClient, err = params.ThePornDBClient.Get()
			if err != nil {
				return nil, err
			}
		}

		var matchlabClient matchlab.Client
		if params.MatchLabConfig.IsConfigured() {
			matchlabClient, err = params.MatchLabClient.Get()
			if err != nil {
				return nil, err
			}
		}

		return compiler{
			options: []compilerOption{
				compilerFeatures(defaultFeatures),
				celEnvOption,
			},
			dependencies: dependencies{
				search: localSearchSemaphore{
					search:    localSearch{s},
					semaphore: make(chan struct{}, 1),
				},
				tmdbClient:          newCachedTMDBClient(tmdbClient),
				tmdbLanguage:        tmdbLanguage,
				omdbClient:          omdbClient,
				theporndbClient:     theporndbClient,
				matchlabClient:      matchlabClient,
				webhookClient:       newWebhookHTTPClient(params.Config.Webhook),
				webhookConfig:       params.Config.Webhook,
				externalClassifiers: externalRegistry,
				llmClassifier:       llmClassifier,
				llmMinConfidence:    params.Config.LLM.MinConfidence,
			},
		}, nil
	})
	lsrc := lazy.New[Source](func() (Source, error) {
		src, err := newSourceProvider(
			params.Config,
			params.TmdbConfig,
			params.OmdbConfig,
			params.ThePornDBConfig,
			params.MatchLabConfig,
		).source()
		if err != nil {
			return Source{}, err
		}

		if _, ok := src.Workflows[params.Config.Workflow]; !ok {
			return Source{}, fmt.Errorf("default workflow '%s' not found", params.Config.Workflow)
		}

		return src, nil
	})

	return Result{
		Compiler: lc,
		Source:   lsrc,
		Runner: lazy.New(func() (Runner, error) {
			src, err := lsrc.Get()
			if err != nil {
				return nil, err
			}
			c, err := lc.Get()
			if err != nil {
				return nil, err
			}
			r, err := c.Compile(src)
			if err != nil {
				return nil, err
			}

			return runnerSemaphore{
				runner:    r,
				semaphore: make(chan struct{}, params.Config.Concurrency),
			}, nil
		}),
	}
}
