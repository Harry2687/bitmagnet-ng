package external

import (
	"context"
	"slices"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
)

const (
	contentTypeUnknown = "unknown"
	maxRequestFiles    = 100
)

// Classifier classifies a single torrent using an external HTTP classification service.
type Classifier interface {
	Classify(ctx context.Context, input Input) (Output, error)
	Config() ResolvedProvider
}

// Input carries torrent metadata and current classification state sent to an external classifier.
type Input struct {
	Torrent        TorrentPayload        `json:"torrent"`
	Classification ClassificationPayload `json:"classification"`
}

// TorrentPayload describes the torrent being classified.
type TorrentPayload struct {
	InfoHash    string        `json:"info_hash"`
	Name        string        `json:"name"`
	BaseName    string        `json:"base_name"`
	Size        uint          `json:"size"`
	FilesStatus string        `json:"files_status"`
	FilesCount  *uint         `json:"files_count,omitempty"`
	Extension   string        `json:"extension,omitempty"`
	Seeders     *uint         `json:"seeders,omitempty"`
	Leechers    *uint         `json:"leechers,omitempty"`
	Files       []FilePayload `json:"files,omitempty"`
}

// FilePayload describes an individual file inside a multi-file torrent.
type FilePayload struct {
	Path      string `json:"path"`
	Size      uint   `json:"size"`
	Extension string `json:"extension,omitempty"`
}

// ClassificationPayload captures the classification fields produced so far in the workflow.
type ClassificationPayload struct {
	ContentType     string   `json:"content_type"`
	BaseTitle       string   `json:"base_title,omitempty"`
	Year            uint16   `json:"year,omitempty"`
	Languages       []string `json:"languages,omitempty"`
	Episodes        string   `json:"episodes,omitempty"`
	VideoResolution string   `json:"video_resolution,omitempty"`
	VideoSource     string   `json:"video_source,omitempty"`
	VideoCodec      string   `json:"video_codec,omitempty"`
	Video3D         string   `json:"video_3d,omitempty"`
	VideoModifier   string   `json:"video_modifier,omitempty"`
	ReleaseGroup    string   `json:"release_group,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	ContentSource   string   `json:"content_source,omitempty"`
	ContentID       string   `json:"content_id,omitempty"`
}

// Output represents normalized updates returned by an external classifier.
type Output struct {
	ContentType       *string  `json:"content_type,omitempty"`
	BaseTitle         *string  `json:"base_title,omitempty"`
	Year              *uint16  `json:"year,omitempty"`
	Episodes          *string  `json:"episodes,omitempty"`
	Languages         []string `json:"languages,omitempty"`
	Tags              []string `json:"tags,omitempty"`
	AddTags           []string `json:"add_tags,omitempty"`
	RemoveTags        []string `json:"remove_tags,omitempty"`
	RemoveTagPrefixes []string `json:"remove_tag_prefixes,omitempty"`
	Delete            bool     `json:"delete,omitempty"`
	Unmatched         bool     `json:"unmatched,omitempty"`
	Confidence        *float64 `json:"confidence,omitempty"`
}

// BuildInput constructs an Input payload from a torrent model and current classification result.
func BuildInput(t model.Torrent, cl classification.Result) Input {
	torrentPayload := TorrentPayload{
		InfoHash:    t.InfoHash.String(),
		Name:        t.Name,
		BaseName:    t.BaseName(),
		Size:        t.Size,
		FilesStatus: string(t.FilesStatus),
	}

	if t.FilesCount.Valid {
		fc := t.FilesCount.Uint
		torrentPayload.FilesCount = &fc
	}

	if t.Extension.Valid {
		torrentPayload.Extension = t.Extension.String
	}

	if seeders := t.Seeders(); seeders.Valid {
		s := seeders.Uint
		torrentPayload.Seeders = &s
	}

	if leechers := t.Leechers(); leechers.Valid {
		l := leechers.Uint
		torrentPayload.Leechers = &l
	}

	if len(t.Files) > 0 {
		limit := min(len(t.Files), maxRequestFiles)
		files := make([]FilePayload, 0, limit)

		for _, f := range t.Files[:limit] {
			fp := FilePayload{
				Path: f.Path,
				Size: f.Size,
			}
			if f.Extension.Valid {
				fp.Extension = f.Extension.String
			}

			files = append(files, fp)
		}

		torrentPayload.Files = files
	}

	contentType := contentTypeUnknown
	if cl.ContentType.Valid {
		contentType = string(cl.ContentType.ContentType)
	}

	clPayload := ClassificationPayload{
		ContentType:     contentType,
		BaseTitle:       cl.BaseTitle.String,
		Year:            uint16(cl.Date.Year),
		Episodes:        cl.Episodes.String(),
		VideoResolution: string(cl.VideoResolution.VideoResolution),
		VideoSource:     string(cl.VideoSource.VideoSource),
		VideoCodec:      string(cl.VideoCodec.VideoCodec),
		Video3D:         string(cl.Video3D.Video3D),
		VideoModifier:   string(cl.VideoModifier.VideoModifier),
		ReleaseGroup:    cl.ReleaseGroup.String,
	}

	if len(cl.Languages) > 0 {
		langs := make([]string, 0, len(cl.Languages))
		for lang := range cl.Languages {
			langs = append(langs, string(lang))
		}

		slices.Sort(langs)
		clPayload.Languages = langs
	}

	if len(cl.Tags) > 0 {
		tags := make([]string, 0, len(cl.Tags))
		for tag := range cl.Tags {
			tags = append(tags, tag)
		}

		slices.Sort(tags)
		clPayload.Tags = tags
	}

	if cl.Content != nil {
		clPayload.ContentSource = cl.Content.Source
		clPayload.ContentID = cl.Content.ID
	}

	return Input{
		Torrent:        torrentPayload,
		Classification: clPayload,
	}
}
