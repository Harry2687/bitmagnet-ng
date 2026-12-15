package matchlab

import (
	"errors"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

func MatchToModel(resp MatchResponse, fallbackType model.ContentType) (model.Content, error) {
	id := strings.TrimSpace(resp.ID)
	title := strings.TrimSpace(resp.Title)

	if id == "" || title == "" {
		return model.Content{}, errors.New("matchlab response missing id or title")
	}

	contentType := fallbackType
	if contentType == "" {
		contentType = model.ContentTypeTvShow
	}

	if rawType := strings.TrimSpace(resp.Type); rawType != "" {
		if parsed, err := model.ParseContentType(rawType); err == nil {
			contentType = parsed
		}
	}

	var releaseDate model.Date

	if trimmedDate := strings.TrimSpace(resp.ReleaseDate); trimmedDate != "" {
		if parsed, err := model.NewDateFromIsoString(trimmedDate); err == nil {
			releaseDate = parsed
		}
	}

	releaseYear := releaseDate.Year
	if releaseYear.IsNil() && resp.Year >= 1888 && resp.Year <= 2100 {
		releaseYear = model.Year(resp.Year)
		releaseDate.Year = releaseYear
	}

	collections := make([]model.ContentCollection, 0, len(resp.Genres))

	for _, rawGenre := range resp.Genres {
		genre := strings.TrimSpace(rawGenre)
		if genre == "" {
			continue
		}

		collections = append(collections, model.ContentCollection{
			Type:   "genre",
			Source: model.SourceMatchLab,
			ID:     slugifyID(genre),
			Name:   genre,
		})
	}

	var attributes []model.ContentAttribute

	appendIDAttr := func(source, val string) {
		trimmed := strings.TrimSpace(val)
		if trimmed != "" {
			attributes = append(attributes, model.ContentAttribute{
				Source: source,
				Key:    "id",
				Value:  trimmed,
			})
		}
	}

	appendIDAttr(model.SourceTmdb, resp.ExternalIDs.TMDB)
	appendIDAttr(model.SourceImdb, resp.ExternalIDs.IMDb)
	appendIDAttr(model.SourceTvdb, resp.ExternalIDs.TVDB)
	appendIDAttr(model.SourceAniDB, resp.ExternalIDs.AniDB)

	if poster := strings.TrimSpace(resp.PosterURL); poster != "" {
		attributes = append(attributes, model.ContentAttribute{
			Source: model.SourceMatchLab,
			Key:    "poster_url",
			Value:  poster,
		})
	}

	origTitle := strings.TrimSpace(resp.OriginalTitle)
	overview := strings.TrimSpace(resp.Overview)

	return model.Content{
		Type:             contentType,
		Source:           model.SourceMatchLab,
		ID:               id,
		Title:            title,
		ReleaseDate:      releaseDate,
		ReleaseYear:      releaseYear,
		OriginalLanguage: model.ParseLanguage(strings.TrimSpace(resp.OriginalLanguage)),
		OriginalTitle: model.NullString{
			String: origTitle,
			Valid:  origTitle != "",
		},
		Overview: model.NullString{
			String: overview,
			Valid:  overview != "",
		},
		Collections: collections,
		Attributes:  attributes,
	}, nil
}

func slugifyID(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	replacer := strings.NewReplacer(" ", "-", "_", "-", "/", "-")

	return replacer.Replace(lower)
}
