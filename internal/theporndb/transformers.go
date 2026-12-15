package theporndb

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

func SceneToModel(scene Scene) (model.Content, error) {
	id := strings.TrimSpace(scene.ID)
	if id == "" {
		id = strings.TrimSpace(scene.Slug)
	}

	title := strings.TrimSpace(scene.Title)
	if id == "" || title == "" {
		return model.Content{}, errors.New("theporndb scene missing id or title")
	}

	var releaseDate model.Date

	if trimmedDate := strings.TrimSpace(scene.Date); trimmedDate != "" {
		if parsed, err := model.NewDateFromIsoString(trimmedDate); err == nil {
			releaseDate = parsed
		}
	}

	collections := make([]model.ContentCollection, 0, len(scene.Performers)+len(scene.Tags)+1)

	if scene.Site != nil && strings.TrimSpace(scene.Site.Name) != "" {
		siteID := rawIDOrFallback(scene.Site.ID, scene.Site.Slug, scene.Site.Name)
		collections = append(collections, model.ContentCollection{
			Type:   "studio",
			Source: model.SourceThePornDB,
			ID:     siteID,
			Name:   strings.TrimSpace(scene.Site.Name),
		})
	}

	for _, perf := range scene.Performers {
		name := strings.TrimSpace(perf.Name)
		if name == "" {
			continue
		}

		collections = append(collections, model.ContentCollection{
			Type:   "performer",
			Source: model.SourceThePornDB,
			ID:     rawIDOrFallback(perf.ID, perf.Slug, name),
			Name:   name,
		})
	}

	for _, tag := range scene.Tags {
		name := strings.TrimSpace(tag.Name)
		if name == "" {
			continue
		}

		collections = append(collections, model.ContentCollection{
			Type:   "genre",
			Source: model.SourceThePornDB,
			ID:     rawIDOrFallback(tag.ID, tag.Slug, name),
			Name:   name,
		})
	}

	var attributes []model.ContentAttribute

	poster := strings.TrimSpace(scene.Poster)
	if poster == "" {
		poster = strings.TrimSpace(scene.Image)
	}

	if poster != "" {
		attributes = append(attributes, model.ContentAttribute{
			Source: model.SourceThePornDB,
			Key:    "poster_url",
			Value:  poster,
		})
	}

	if sceneURL := strings.TrimSpace(scene.URL); sceneURL != "" {
		attributes = append(attributes, model.ContentAttribute{
			Source: model.SourceThePornDB,
			Key:    "url",
			Value:  sceneURL,
		})
	}

	var runtime model.NullUint16

	if scene.Duration > 0 && scene.Duration/60 <= 65535 {
		mins := scene.Duration / 60
		if mins == 0 {
			mins = 1
		}

		runtime = model.NullUint16{Uint16: uint16(mins), Valid: true}
	}

	overview := strings.TrimSpace(scene.Description)

	return model.Content{
		Type:        model.ContentTypeXxx,
		Source:      model.SourceThePornDB,
		ID:          id,
		Title:       title,
		ReleaseDate: releaseDate,
		ReleaseYear: releaseDate.Year,
		Adult:       model.NewNullBool(true),
		Overview: model.NullString{
			String: overview,
			Valid:  overview != "",
		},
		Runtime:     runtime,
		Collections: collections,
		Attributes:  attributes,
	}, nil
}

func rawIDOrFallback(raw json.RawMessage, slug, name string) string {
	trimmed := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if trimmed != "" && trimmed != "null" {
		return trimmed
	}

	if s := strings.TrimSpace(slug); s != "" {
		return s
	}

	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), " ", "-"))
}
