package omdb

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

const notAvailable = "N/A"

func TitleResponseToModel(resp TitleResponse) (model.Content, error) {
	if strings.TrimSpace(resp.Title) == "" || strings.TrimSpace(resp.IMDbID) == "" {
		return model.Content{}, errors.New("omdb response missing title or imdbID")
	}

	contentType := model.ContentTypeMovie
	if strings.EqualFold(strings.TrimSpace(resp.Type), "series") {
		contentType = model.ContentTypeTvShow
	}

	releaseDate, releaseYear := parseOMDbDateAndYear(resp.Released, resp.Year)

	var collections []model.ContentCollection

	if resp.Genre != "" && !strings.EqualFold(resp.Genre, notAvailable) {
		for _, rawGenre := range strings.Split(resp.Genre, ",") {
			genre := strings.TrimSpace(rawGenre)
			if genre == "" {
				continue
			}

			collections = append(collections, model.ContentCollection{
				Type:   "genre",
				Source: model.SourceOmdb,
				ID:     slugifyID(genre),
				Name:   genre,
			})
		}
	}

	attributes := []model.ContentAttribute{
		{
			Source: model.SourceImdb,
			Key:    "id",
			Value:  strings.TrimSpace(resp.IMDbID),
		},
	}

	if poster := strings.TrimSpace(resp.Poster); poster != "" && !strings.EqualFold(poster, notAvailable) {
		if strings.HasPrefix(poster, "http://") || strings.HasPrefix(poster, "https://") {
			attributes = append(attributes, model.ContentAttribute{
				Source: model.SourceOmdb,
				Key:    "poster_url",
				Value:  poster,
			})
		}
	}

	var overview model.NullString
	if plot := strings.TrimSpace(resp.Plot); plot != "" && !strings.EqualFold(plot, notAvailable) {
		overview = model.NewNullString(plot)
	}

	var origLang model.NullLanguage

	if resp.Language != "" && !strings.EqualFold(resp.Language, notAvailable) {
		firstLang := strings.TrimSpace(strings.Split(resp.Language, ",")[0])
		origLang = model.ParseLanguage(firstLang)
	}

	return model.Content{
		Type:             contentType,
		Source:           model.SourceOmdb,
		ID:               strings.TrimSpace(resp.IMDbID),
		Title:            strings.TrimSpace(resp.Title),
		ReleaseDate:      releaseDate,
		ReleaseYear:      releaseYear,
		OriginalLanguage: origLang,
		Overview:         overview,
		Runtime:          parseOMDbRuntime(resp.Runtime),
		VoteAverage:      parseOMDbRating(resp.IMDbRating),
		VoteCount:        parseOMDbVotes(resp.IMDbVotes),
		Collections:      collections,
		Attributes:       attributes,
	}, nil
}

func parseOMDbDateAndYear(released, yearStr string) (model.Date, model.Year) {
	if trimmed := strings.TrimSpace(released); trimmed != "" && !strings.EqualFold(trimmed, notAvailable) {
		if parsed, err := time.Parse("02 Jan 2006", trimmed); err == nil {
			d := model.NewDateFromTime(parsed)
			return d, d.Year
		}
	}

	trimmedYear := strings.TrimSpace(yearStr)
	if len(trimmedYear) >= 4 {
		if y, err := strconv.ParseUint(trimmedYear[:4], 10, 16); err == nil && y >= 1888 && y <= 2100 {
			return model.Date{Year: model.Year(y)}, model.Year(y)
		}
	}

	return model.Date{}, 0
}

func parseOMDbRuntime(raw string) model.NullUint16 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, notAvailable) {
		return model.NullUint16{}
	}

	parts := strings.Fields(trimmed)
	if len(parts) == 0 {
		return model.NullUint16{}
	}

	mins, err := strconv.ParseUint(parts[0], 10, 16)
	if err != nil || mins == 0 {
		return model.NullUint16{}
	}

	return model.NullUint16{Uint16: uint16(mins), Valid: true}
}

func parseOMDbRating(raw string) model.NullFloat32 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, notAvailable) {
		return model.NullFloat32{}
	}

	val, err := strconv.ParseFloat(trimmed, 32)
	if err != nil {
		return model.NullFloat32{}
	}

	return model.NewNullFloat32(float32(val))
}

func parseOMDbVotes(raw string) model.NullUint {
	trimmed := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if trimmed == "" || strings.EqualFold(trimmed, notAvailable) {
		return model.NullUint{}
	}

	val, err := strconv.ParseUint(trimmed, 10, 32)
	if err != nil {
		return model.NullUint{}
	}

	return model.NewNullUint(uint(val))
}

func slugifyID(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	replacer := strings.NewReplacer(" ", "-", "_", "-", "/", "-")

	return replacer.Replace(lower)
}
