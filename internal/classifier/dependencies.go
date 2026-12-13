package classifier

import (
	"net/http"

	"github.com/Harry2687/bitmagnet-ng/internal/classifier/llm"
	"github.com/Harry2687/bitmagnet-ng/internal/matchlab"
	"github.com/Harry2687/bitmagnet-ng/internal/model"
	"github.com/Harry2687/bitmagnet-ng/internal/omdb"
	"github.com/Harry2687/bitmagnet-ng/internal/theporndb"
	"github.com/Harry2687/bitmagnet-ng/internal/tmdb"
)

type dependencies struct {
	search           LocalSearch
	tmdbClient       tmdb.Client
	tmdbLanguage     model.NullString
	omdbClient       omdb.Client
	theporndbClient  theporndb.Client
	matchlabClient   matchlab.Client
	webhookClient    *http.Client
	webhookConfig    WebhookConfig
	llmClassifier    llm.Classifier
	llmMinConfidence float64
}
