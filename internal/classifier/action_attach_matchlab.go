package classifier

import (
	"errors"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/matchlab"
)

const (
	attachMatchLabContentBySearchName = "attach_matchlab_content_by_search"
	flagMatchLabEnabled               = "matchlab_enabled"
)

type attachMatchLabContentBySearchAction struct{}

func (attachMatchLabContentBySearchAction) name() string {
	return attachMatchLabContentBySearchName
}

var attachMatchLabContentBySearchPayloadSpec = payloadLiteral[string]{
	literal:     attachMatchLabContentBySearchName,
	description: "Attempt to attach content from the MatchLab API with cross-provider IDs",
}

func (attachMatchLabContentBySearchAction) compileAction(ctx compilerContext) (action, error) {
	if _, err := attachMatchLabContentBySearchPayloadSpec.Unmarshal(ctx); err != nil {
		return action{}, ctx.error(err)
	}

	return action{
		run: executeAttachMatchLabBySearch,
	}, nil
}

func (attachMatchLabContentBySearchAction) JSONSchema() JSONSchema {
	return attachMatchLabContentBySearchPayloadSpec.JSONSchema()
}

func executeAttachMatchLabBySearch(ctx executionContext) (classification.Result, error) {
	cl := ctx.result
	if ctx.matchlabClient == nil {
		return cl, classification.ErrUnmatched
	}

	title := strings.TrimSpace(cl.BaseTitle.String)
	if title == "" {
		return cl, classification.ErrUnmatched
	}

	resp, err := ctx.matchlabClient.Match(ctx.Context, matchlab.MatchRequest{
		Title:       title,
		RawName:     ctx.torrent.Name,
		ContentType: cl.ContentType.ContentType,
		Year:        cl.Date.Year,
	})
	if err != nil {
		if errors.Is(err, matchlab.ErrNotFound) {
			return cl, classification.ErrUnmatched
		}

		return cl, err
	}

	content, err := matchlab.MatchToModel(resp, cl.ContentType.ContentType)
	if err != nil {
		return cl, classification.ErrUnmatched
	}

	cl.AttachContent(&content)

	return cl, nil
}
