package importer

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
)

const (
	btihPrefix    = "urn:btih:"
	btihHexLen    = 40
	btihBase32Len = 32
)

type ItemFile struct {
	Path string `json:"path"`
	Size uint   `json:"size"`
}

type Item struct {
	Source          string                    `json:"source"`
	InfoHash        protocol.ID               `json:"infoHash"`
	MagnetURI       string                    `json:"magnetUri,omitempty"`
	Name            string                    `json:"name"`
	Size            uint                      `json:"size"`
	Private         bool                      `json:"private"`
	Files           []ItemFile                `json:"files,omitempty"`
	Tags            []string                  `json:"tags,omitempty"`
	Seeders         model.NullUint            `json:"seeders"`
	Leechers        model.NullUint            `json:"leechers"`
	Languages       model.Languages           `json:"languages,omitempty"`
	ContentType     model.NullContentType     `json:"contentType"`
	ContentSource   model.NullString          `json:"contentSource"`
	ContentID       model.NullString          `json:"contentId"`
	Title           model.NullString          `json:"title"`
	ReleaseDate     model.Date                `json:"releaseDate"`
	ReleaseYear     model.Year                `json:"releaseYear"`
	Episodes        model.Episodes            `json:"episodes,omitempty"`
	VideoResolution model.NullVideoResolution `json:"videoResolution"`
	VideoSource     model.NullVideoSource     `json:"videoSource"`
	VideoCodec      model.NullVideoCodec      `json:"videoCodec"`
	Video3D         model.NullVideo3D         `json:"video3d"`
	VideoModifier   model.NullVideoModifier   `json:"videoModifier"`
	ReleaseGroup    model.NullString          `json:"releaseGroup"`
	PublishedAt     time.Time                 `json:"publishedAt"`
	FetchMetadata   bool                      `json:"fetchMetadata,omitempty"`
}

type MagnetInfo struct {
	InfoHash protocol.ID
	Name     string
	Size     uint
}

func ParseMagnetURI(raw string) (MagnetInfo, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return MagnetInfo{}, fmt.Errorf("invalid magnet URI: %w", err)
	}

	if !strings.EqualFold(u.Scheme, "magnet") {
		return MagnetInfo{}, fmt.Errorf("expected magnet scheme, got %q", u.Scheme)
	}

	q := u.Query()

	var infoHash protocol.ID

	foundHash := false

	for _, xt := range q["xt"] {
		lower := strings.ToLower(strings.TrimSpace(xt))
		if !strings.HasPrefix(lower, btihPrefix) {
			continue
		}

		rawHash := strings.TrimSpace(xt[len(btihPrefix):])

		switch len(rawHash) {
		case btihHexLen:
			parsed, parseErr := protocol.ParseID(rawHash)
			if parseErr != nil {
				return MagnetInfo{}, fmt.Errorf("invalid hex btih in magnet URI: %w", parseErr)
			}

			infoHash = parsed
			foundHash = true
		case btihBase32Len:
			decoded, decErr := base32.StdEncoding.WithPadding(base32.NoPadding).
				DecodeString(strings.ToUpper(rawHash))
			if decErr != nil {
				return MagnetInfo{}, fmt.Errorf("invalid base32 btih in magnet URI: %w", decErr)
			}

			parsed, parseErr := protocol.ParseID(hex.EncodeToString(decoded))
			if parseErr != nil {
				return MagnetInfo{}, fmt.Errorf("invalid decoded btih in magnet URI: %w", parseErr)
			}

			infoHash = parsed
			foundHash = true
		}

		if foundHash {
			break
		}
	}

	if !foundHash {
		return MagnetInfo{}, errors.New("magnet URI missing valid urn:btih infohash")
	}

	var size uint

	if xl := strings.TrimSpace(q.Get("xl")); xl != "" {
		if parsedSize, parseErr := strconv.ParseUint(
			xl,
			10,
			64,
		); parseErr == nil &&
			parsedSize <= math.MaxUint {
			size = uint(parsedSize)
		}
	}

	return MagnetInfo{
		InfoHash: infoHash,
		Name:     strings.TrimSpace(q.Get("dn")),
		Size:     size,
	}, nil
}

func (item *Item) NormalizeAndValidate() error {
	if trimmedMagnet := strings.TrimSpace(item.MagnetURI); trimmedMagnet != "" {
		parsed, err := ParseMagnetURI(trimmedMagnet)
		if err != nil {
			return err
		}

		if item.InfoHash == (protocol.ID{}) {
			item.InfoHash = parsed.InfoHash
		}

		if strings.TrimSpace(item.Name) == "" && parsed.Name != "" {
			item.Name = parsed.Name
		}

		if item.Size == 0 && parsed.Size > 0 {
			item.Size = parsed.Size
		}
	}

	item.Source = strings.TrimSpace(item.Source)
	if item.Source == "" {
		return errors.New("source is required")
	}

	if item.InfoHash == (protocol.ID{}) {
		return errors.New("infoHash or magnetUri with btih is required")
	}

	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" && !item.FetchMetadata {
		return errors.New("name is required unless fetchMetadata is true")
	}

	if len(item.Files) > 0 {
		var totalSize uint64

		cleanedFiles := make([]ItemFile, 0, len(item.Files))

		for _, f := range item.Files {
			path := strings.TrimSpace(f.Path)
			if path == "" {
				return errors.New("file path must not be empty")
			}

			cleanedFiles = append(cleanedFiles, ItemFile{
				Path: path,
				Size: f.Size,
			})

			if uint64(f.Size) <= math.MaxUint64-totalSize {
				totalSize += uint64(f.Size)
			}
		}

		item.Files = cleanedFiles
		if item.Size == 0 && totalSize <= math.MaxUint {
			item.Size = uint(totalSize)
		}
	}

	if len(item.Tags) > 0 {
		seenTags := make(map[string]struct{}, len(item.Tags))
		cleanedTags := make([]string, 0, len(item.Tags))

		for _, rawTag := range item.Tags {
			tag := strings.TrimSpace(rawTag)
			if err := model.ValidateTagName(tag); err != nil {
				return fmt.Errorf("invalid tag %q: %w", rawTag, err)
			}

			if _, dup := seenTags[tag]; dup {
				continue
			}

			seenTags[tag] = struct{}{}

			cleanedTags = append(cleanedTags, tag)
		}

		item.Tags = cleanedTags
	}

	if item.ReleaseYear.IsNil() && !item.ReleaseDate.Year.IsNil() {
		item.ReleaseYear = item.ReleaseDate.Year
	}

	return nil
}
