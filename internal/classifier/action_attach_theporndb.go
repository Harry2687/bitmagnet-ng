package classifier

import (
	"errors"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/theporndb"
)

const (
	attachThePornDBContentBySearchName = "attach_theporndb_content_by_search"
	flagThePornDBEnabled               = "theporndb_enabled"
)

type attachThePornDBContentBySearchAction struct{}

func (attachThePornDBContentBySearchAction) name() string {
	return attachThePornDBContentBySearchName
}

var attachThePornDBContentBySearchPayloadSpec = payloadLiteral[string]{
	literal:     attachThePornDBContentBySearchName,
	description: "Attempt to attach adult content from ThePornDB by title and release date",
}

func (attachThePornDBContentBySearchAction) compileAction(ctx compilerContext) (action, error) {
	if _, err := attachThePornDBContentBySearchPayloadSpec.Unmarshal(ctx); err != nil {
		return action{}, ctx.error(err)
	}

	return action{
		run: executeAttachThePornDBBySearch,
	}, nil
}

func (attachThePornDBContentBySearchAction) JSONSchema() JSONSchema {
	return attachThePornDBContentBySearchPayloadSpec.JSONSchema()
}

func executeAttachThePornDBBySearch(ctx executionContext) (classification.Result, error) {
	cl := ctx.result
	if ctx.theporndbClient == nil || cl.ContentType.ContentType != model.ContentTypeXxx {
		return cl, classification.ErrUnmatched
	}

	query := strings.TrimSpace(cl.BaseTitle.String)
	if query == "" {
		query = strings.TrimSpace(ctx.torrent.BaseName())
	}

	if query == "" {
		return cl, classification.ErrUnmatched
	}

	scenes, err := ctx.theporndbClient.SearchScenes(ctx.Context, query, cl.Date)
	if err != nil {
		if errors.Is(err, theporndb.ErrNotFound) {
			return cl, classification.ErrUnmatched
		}

		return cl, err
	}

	bestMatch, ok := levenshteinFindBestMatch(
		query,
		scenes,
		func(s theporndb.Scene) []string {
			candidates := []string{s.Title}
			if s.Site != nil && s.Site.Name != "" {
				candidates = append(candidates, s.Site.Name+" "+s.Title)
			}

			return candidates
		},
	)
	if !ok {
		return cl, classification.ErrUnmatched
	}

	content, err := theporndb.SceneToModel(bestMatch)
	if err != nil {
		return cl, classification.ErrUnmatched
	}

	cl.AttachContent(&content)

	return cl, nil
}
