package importer

import (
	"encoding/base32"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xeipuuv/gojsonschema"
)

func TestParseMagnetURI(t *testing.T) {
	t.Parallel()

	t.Run("parses hex btih, display name, and exact length", func(t *testing.T) {
		t.Parallel()

		info, err := ParseMagnetURI(
			"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=Example+Movie+2024&xl=123456789",
		)
		require.NoError(t, err)
		assert.Equal(t, protocol.MustParseID("0123456789abcdef0123456789abcdef01234567"), info.InfoHash)
		assert.Equal(t, "Example Movie 2024", info.Name)
		assert.Equal(t, uint(123456789), info.Size)
	})

	t.Run("parses base32 btih", func(t *testing.T) {
		t.Parallel()

		expected := protocol.MustParseID("0123456789abcdef0123456789abcdef01234567")
		b32 := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(expected[:])

		info, err := ParseMagnetURI("magnet:?xt=urn:btih:" + b32 + "&dn=Base32+Test")
		require.NoError(t, err)
		assert.Equal(t, expected, info.InfoHash)
		assert.Equal(t, "Base32 Test", info.Name)
	})

	t.Run("rejects invalid magnet URI", func(t *testing.T) {
		t.Parallel()

		_, err := ParseMagnetURI("https://example.com/not-a-magnet")
		require.Error(t, err)

		_, err = ParseMagnetURI("magnet:?dn=MissingHash")
		require.Error(t, err)
	})
}

func TestItemNormalizeValidateAndCreateTorrentModel(t *testing.T) {
	t.Parallel()

	const (
		tagAnime      = "anime"
		tagHD         = "1080p"
		bareSourceKey = "bare-list"
	)

	t.Run(
		"populates files, size sum, tags, languages, seeders, and releaseYear from releaseDate",
		func(t *testing.T) {
			t.Parallel()

			item := Item{
				Source:      "custom-feed",
				MagnetURI:   "magnet:?xt=urn:btih:abcdef0123456789abcdef0123456789abcdef01&dn=Show.S01",
				Files:       []ItemFile{{Path: "ep1.mkv", Size: 500}, {Path: "ep2.mkv", Size: 700}},
				Tags:        []string{tagAnime, tagHD, tagAnime},
				Seeders:     model.NewNullUint(42),
				Leechers:    model.NewNullUint(5),
				Languages:   model.Languages{model.Language("ja"): {}},
				ContentType: model.NewNullContentType(model.ContentTypeTvShow),
				ReleaseDate: model.Date{Year: 2024, Month: 1, Day: 15},
			}

			require.NoError(t, item.NormalizeAndValidate())
			assert.Equal(t, uint(1200), item.Size)
			assert.Equal(t, model.Year(2024), item.ReleaseYear)
			assert.Equal(t, []string{tagAnime, tagHD}, item.Tags)

			tm := createTorrentModel(Info{ID: "imp-1"}, item)
			assert.Equal(t, model.FilesStatusMulti, tm.FilesStatus)
			assert.Equal(t, uint(2), tm.FilesCount.Uint)
			assert.Len(t, tm.Files, 2)
			assert.Len(t, tm.Tags, 2)
			assert.Equal(t, uint(42), tm.Sources[0].Seeders.Uint)
			assert.Equal(t, uint(5), tm.Sources[0].Leechers.Uint)
			assert.Equal(t, model.Year(2024), tm.Hint.ReleaseYear)
			assert.Contains(t, tm.Hint.Languages, model.Language("ja"))
		},
	)

	t.Run("allows bare infohash when fetchMetadata is true and rejects invalid tags", func(t *testing.T) {
		t.Parallel()

		bare := Item{
			Source:        bareSourceKey,
			InfoHash:      protocol.MustParseID("1111111111111111111111111111111111111111"),
			FetchMetadata: true,
		}
		require.NoError(t, bare.NormalizeAndValidate())

		missingName := Item{
			Source:   bareSourceKey,
			InfoHash: protocol.MustParseID("1111111111111111111111111111111111111111"),
		}
		require.Error(t, missingName.NormalizeAndValidate())

		badTag := Item{
			Source:   bareSourceKey,
			InfoHash: protocol.MustParseID("1111111111111111111111111111111111111111"),
			Name:     "Valid Name",
			Tags:     []string{"NOT VALID TAG"},
		}
		require.Error(t, badTag.NormalizeAndValidate())
	})
}

func TestImportJSONSchema(t *testing.T) {
	t.Parallel()

	sample := map[string]any{
		"source":        "rss-feed",
		"infoHash":      "0123456789abcdef0123456789abcdef01234567",
		"name":          "Example.Movie.2024.1080p.mkv",
		"size":          1500000000,
		"files":         []map[string]any{{"path": "Example.Movie.2024.1080p.mkv", "size": 1500000000}},
		"tags":          []string{"1080p", "bluray"},
		"seeders":       10,
		"leechers":      2,
		"contentType":   "movie",
		"fetchMetadata": false,
	}

	sampleJSON, err := json.Marshal(sample)
	require.NoError(t, err)

	for _, schemaName := range []string{"import-1.0.json", "import-0.1.json"} {
		schemaBytes, readErr := os.ReadFile(filepath.Join("..", "..", "docs", "public", "schemas", schemaName))
		require.NoError(t, readErr)

		res, valErr := gojsonschema.Validate(
			gojsonschema.NewBytesLoader(schemaBytes),
			gojsonschema.NewBytesLoader(sampleJSON),
		)
		require.NoError(t, valErr)
		assert.True(t, res.Valid(), "%s validation errors: %v", schemaName, res.Errors())
	}
}
