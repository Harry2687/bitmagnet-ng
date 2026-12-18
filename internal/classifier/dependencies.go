package classifier

import (
	"net/http"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/external"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/llm"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/matchlab"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/omdb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/theporndb"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/tmdb"
)

type dependencies struct {
	search              LocalSearch
	tmdbClient          tmdb.Client
	tmdbLanguage        model.NullString
	omdbClient          omdb.Client
	theporndbClient     theporndb.Client
	matchlabClient      matchlab.Client
	webhookClient       *http.Client
	webhookConfig       WebhookConfig
	externalClassifiers *external.Registry
	llmClassifier       llm.Classifier
	llmMinConfidence    float64
}
