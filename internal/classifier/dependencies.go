package classifier

import (
	"net/http"

	"github.com/bitmagnet-io/bitmagnet/internal/classifier/llm"
	"github.com/bitmagnet-io/bitmagnet/internal/model"
	"github.com/bitmagnet-io/bitmagnet/internal/tmdb"
)

type dependencies struct {
	search           LocalSearch
	tmdbClient       tmdb.Client
	tmdbLanguage     model.NullString
	webhookClient    *http.Client
	webhookConfig    WebhookConfig
	llmClassifier    llm.Classifier
	llmMinConfidence float64
}
