package export

import (
	"encoding/json"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

const FormatVersion = 1

type RecordType string

const (
	RecordTypeManifest          RecordType = "manifest"
	RecordTypeMetadataSource    RecordType = "metadata_source"
	RecordTypeContentCollection RecordType = "content_collection"
	RecordTypeContent           RecordType = "content"
	RecordTypeTorrentSource     RecordType = "torrent_source"
	RecordTypeTorrent           RecordType = "torrent"
	RecordTypeTorrentContent    RecordType = "torrent_content"
	RecordTypeWatermark         RecordType = "watermark"
)

// Envelope wraps a single NDJSON line in an incremental export stream.
type Envelope struct {
	Type RecordType      `json:"type"`
	Data json.RawMessage `json:"data"`
}

// Manifest is emitted as the first NDJSON record of every export stream.
type Manifest struct {
	FormatVersion   int        `json:"formatVersion"`
	ExportedAt      time.Time  `json:"exportedAt"`
	Since           *time.Time `json:"since,omitempty"`
	IncludeContents bool       `json:"includeContents"`
	IncludePieces   bool       `json:"includePieces"`
}

// Watermark is emitted as the final NDJSON record so subsequent runs can resume incrementally.
type Watermark struct {
	NextSince time.Time      `json:"nextSince"`
	Counts    map[string]int `json:"counts"`
}

// ContentCollectionRef references a content_collections row linked to a content item.
type ContentCollectionRef struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	ID     string `json:"id"`
}

// ContentRecord carries a content row together with its attributes and collection references.
type ContentRecord struct {
	Type             model.ContentType      `json:"type"`
	Source           string                 `json:"source"`
	ID               string                 `json:"id"`
	Title            string                 `json:"title"`
	ReleaseDate      model.Date             `json:"releaseDate"`
	ReleaseYear      model.Year             `json:"releaseYear"`
	Adult            model.NullBool         `json:"adult"`
	OriginalLanguage model.NullLanguage     `json:"originalLanguage"`
	OriginalTitle    model.NullString       `json:"originalTitle"`
	Overview         model.NullString       `json:"overview"`
	Runtime          model.NullUint16       `json:"runtime"`
	Popularity       model.NullFloat32      `json:"popularity"`
	VoteAverage      model.NullFloat32      `json:"voteAverage"`
	VoteCount        model.NullUint         `json:"voteCount"`
	CreatedAt        time.Time              `json:"createdAt"`
	UpdatedAt        time.Time              `json:"updatedAt"`
	Attributes       []ContentAttributeItem `json:"attributes,omitempty"`
	CollectionRefs   []ContentCollectionRef `json:"collectionRefs,omitempty"`
}

// ContentAttributeItem is a portable representation of a content_attributes row.
type ContentAttributeItem struct {
	Source    string    `json:"source"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TorrentFileRecord represents a single torrent_files row (omitting the generated extension column).
type TorrentFileRecord struct {
	Index     uint      `json:"index"`
	Path      string    `json:"path"`
	Size      uint      `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TorrentSourceLink represents a torrents_torrent_sources row.
type TorrentSourceLink struct {
	Source      string           `json:"source"`
	ImportID    model.NullString `json:"importId"`
	Seeders     model.NullUint   `json:"seeders"`
	Leechers    model.NullUint   `json:"leechers"`
	PublishedAt *time.Time       `json:"publishedAt,omitempty"`
	CreatedAt   time.Time        `json:"createdAt"`
	UpdatedAt   time.Time        `json:"updatedAt"`
}

// TorrentHintRecord represents a torrent_hints row.
type TorrentHintRecord struct {
	ContentType     model.ContentType         `json:"contentType"`
	ContentSource   model.NullString          `json:"contentSource"`
	ContentID       model.NullString          `json:"contentId"`
	Title           model.NullString          `json:"title"`
	ReleaseYear     model.Year                `json:"releaseYear"`
	Languages       model.Languages           `json:"languages,omitempty"`
	Episodes        model.Episodes            `json:"episodes,omitempty"`
	VideoResolution model.NullVideoResolution `json:"videoResolution"`
	VideoSource     model.NullVideoSource     `json:"videoSource"`
	VideoCodec      model.NullVideoCodec      `json:"videoCodec"`
	Video3D         model.NullVideo3D         `json:"video3d"`
	VideoModifier   model.NullVideoModifier   `json:"videoModifier"`
	ReleaseGroup    model.NullString          `json:"releaseGroup"`
	CreatedAt       time.Time                 `json:"createdAt"`
	UpdatedAt       time.Time                 `json:"updatedAt"`
}

// TorrentPiecesRecord represents an optional torrent_pieces row.
type TorrentPiecesRecord struct {
	PieceLength int64     `json:"pieceLength"`
	Pieces      []byte    `json:"pieces"`
	CreatedAt   time.Time `json:"createdAt"`
}

// TorrentRecord carries a torrent row and its related files, sources, hint, tags, and optional pieces.
type TorrentRecord struct {
	InfoHash    protocol.ID          `json:"infoHash"`
	Name        string               `json:"name"`
	Size        uint                 `json:"size"`
	Private     bool                 `json:"private"`
	FilesStatus model.FilesStatus    `json:"filesStatus"`
	FilesCount  model.NullUint       `json:"filesCount"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	Files       []TorrentFileRecord  `json:"files,omitempty"`
	Sources     []TorrentSourceLink  `json:"sources,omitempty"`
	Hint        *TorrentHintRecord   `json:"hint,omitempty"`
	Tags        []string             `json:"tags,omitempty"`
	Pieces      *TorrentPiecesRecord `json:"pieces,omitempty"`
}

// TorrentContentRecord represents a torrent_contents row (omitting generated id and recomputable tsv).
type TorrentContentRecord struct {
	InfoHash        protocol.ID               `json:"infoHash"`
	ContentType     model.NullContentType     `json:"contentType"`
	ContentSource   model.NullString          `json:"contentSource"`
	ContentID       model.NullString          `json:"contentId"`
	Languages       model.Languages           `json:"languages,omitempty"`
	Episodes        model.Episodes            `json:"episodes,omitempty"`
	VideoResolution model.NullVideoResolution `json:"videoResolution"`
	VideoSource     model.NullVideoSource     `json:"videoSource"`
	VideoCodec      model.NullVideoCodec      `json:"videoCodec"`
	Video3D         model.NullVideo3D         `json:"video3d"`
	VideoModifier   model.NullVideoModifier   `json:"videoModifier"`
	ReleaseGroup    model.NullString          `json:"releaseGroup"`
	Seeders         model.NullUint            `json:"seeders"`
	Leechers        model.NullUint            `json:"leechers"`
	PublishedAt     time.Time                 `json:"publishedAt"`
	Size            uint                      `json:"size"`
	FilesCount      model.NullUint            `json:"filesCount"`
	CreatedAt       time.Time                 `json:"createdAt"`
	UpdatedAt       time.Time                 `json:"updatedAt"`
}
