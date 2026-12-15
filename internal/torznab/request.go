package torznab

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

type SearchRequest struct {
	Profile     Profile
	Query       string
	Type        string
	Cats        []int
	IMDBID      model.NullString
	TMDBID      model.NullString
	TVDBID      model.NullString
	Season      model.NullInt
	Episode     model.NullInt
	EpisodeDate model.Date
	Attrs       []string
	Extended    bool
	Limit       model.NullUint
	Offset      model.NullUint
	BaseURL     string
}
