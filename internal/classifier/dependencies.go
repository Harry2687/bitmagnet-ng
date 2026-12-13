package classifier

import (
	"net/http"

	"github.com/bitmagnet-io/bitmagnet/internal/classifier/llm"
	"github.com/bitmagnet-io/bitmagnet/internal/matchlab"
	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/bitmagnet-io/bitmagnet/internal/omdb"
	"github.com/bitmagnet-io/bitmagnet/internal/theporndb"
	"github.com/bitmagnet-io/bitmagnet/internal/tmdb"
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
