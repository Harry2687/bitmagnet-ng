package classifier

import (
	"errors"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/omdb"
)

const (
	attachOmdbContentByIDName     = "attach_omdb_content_by_id"
	attachOmdbContentBySearchName = "attach_omdb_content_by_search"
	flagOmdbEnabled               = "omdb_enabled"
)

type attachOmdbContentByIDAction struct{}

func (attachOmdbContentByIDAction) name() string {
	return attachOmdbContentByIDName
}

var attachOmdbContentByIDPayloadSpec = payloadLiteral[string]{
	literal:     attachOmdbContentByIDName,
	description: "Use the torrent hint to attach content from the OMDb API by IMDb ID",
}

func (attachOmdbContentByIDAction) compileAction(ctx compilerContext) (action, error) {
	if _, err := attachOmdbContentByIDPayloadSpec.Unmarshal(ctx); err != nil {
		return action{}, ctx.error(err)
	}

	return action{
		run: executeAttachOmdbByID,
	}, nil
}

func (attachOmdbContentByIDAction) JSONSchema() JSONSchema {
	return attachOmdbContentByIDPayloadSpec.JSONSchema()
}

func executeAttachOmdbByID(ctx executionContext) (classification.Result, error) {
	cl := ctx.result
	if ctx.omdbClient == nil {
		return cl, classification.ErrUnmatched
	}

	maybeRef := ctx.torrent.Hint.ContentRef()
	if !maybeRef.Valid {
		return cl, classification.ErrUnmatched
	}

	ref := maybeRef.Val
	if ref.Source != model.SourceImdb && ref.Source != model.SourceOmdb {
		return cl, classification.ErrUnmatched
	}

	resp, err := ctx.omdbClient.GetByIMDbID(ctx.Context, ref.ID)
	if err != nil {
		if errors.Is(err, omdb.ErrNotFound) {
			return cl, classification.ErrUnmatched
		}

		return cl, err
	}

	content, err := omdb.TitleResponseToModel(resp)
	if err != nil {
		return cl, classification.ErrUnmatched
	}

	cl.AttachContent(&content)

	return cl, nil
}

type attachOmdbContentBySearchAction struct{}

func (attachOmdbContentBySearchAction) name() string {
	return attachOmdbContentBySearchName
}

var attachOmdbContentBySearchPayloadSpec = payloadLiteral[string]{
	literal:     attachOmdbContentBySearchName,
	description: "Attempt to attach content from the OMDb API by title and year",
}

func (attachOmdbContentBySearchAction) compileAction(ctx compilerContext) (action, error) {
	if _, err := attachOmdbContentBySearchPayloadSpec.Unmarshal(ctx); err != nil {
		return action{}, ctx.error(err)
	}

	return action{
		run: executeAttachOmdbBySearch,
	}, nil
}

func (attachOmdbContentBySearchAction) JSONSchema() JSONSchema {
	return attachOmdbContentBySearchPayloadSpec.JSONSchema()
}

func executeAttachOmdbBySearch(ctx executionContext) (classification.Result, error) {
	cl := ctx.result
	if ctx.omdbClient == nil || !cl.BaseTitle.Valid {
		return cl, classification.ErrUnmatched
	}

	if cl.ContentType.ContentType != model.ContentTypeTvShow && len(cl.Episodes) > 0 {
		return cl, classification.ErrUnmatched
	}

	resp, err := ctx.omdbClient.SearchByTitle(
		ctx.Context,
		cl.BaseTitle.String,
		cl.ContentType.ContentType,
		cl.Date.Year,
	)
	if err != nil {
		if errors.Is(err, omdb.ErrNotFound) {
			return cl, classification.ErrUnmatched
		}

		return cl, err
	}

	if _, ok := levenshteinFindBestMatch(
		cl.BaseTitle.String,
		[]omdb.TitleResponse{resp},
		func(item omdb.TitleResponse) []string {
			return []string{item.Title}
		},
	); !ok {
		return cl, classification.ErrUnmatched
	}

	content, err := omdb.TitleResponseToModel(resp)
	if err != nil {
		return cl, classification.ErrUnmatched
	}

	cl.AttachContent(&content)

	return cl, nil
}
