package parsers

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/classifier/classification"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVideoContent(t *testing.T) {
	t.Parallel()

	t.Run("parses anime dash numbering with fansub tags and resolution", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "[SubsPlease] Sousou no Frieren - 01 (1080p) [ABCD1234].mkv",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mkv"),
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), attrs.ContentType)
		assert.Equal(t, model.NewNullString("Sousou no Frieren"), attrs.BaseTitle)
		assert.Equal(t, model.Episodes{}.AddEpisode(1, 1), attrs.Episodes)
		assert.Equal(t, model.NewNullVideoResolution(model.VideoResolutionV1080p), attrs.VideoResolution)
	})

	t.Run("strips multiple leading tags and parses v2 anime episode", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "[SubGroup][HEVC] Chainsaw Man - 12v2 [1080p][ENGSUB].mkv",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mkv"),
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), attrs.ContentType)
		assert.Equal(t, model.NewNullString("Chainsaw Man"), attrs.BaseTitle)
		assert.Equal(t, model.Episodes{}.AddEpisode(1, 12), attrs.Episodes)
		assert.Contains(t, attrs.Languages, model.Language("en"))
	})

	t.Run("parses anime episode range without leading tag when video metadata present", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "Attack on Titan - 01 - 03 (1080p)",
			FilesStatus: model.FilesStatusMulti,
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), attrs.ContentType)
		assert.Equal(t, model.NewNullString("Attack on Titan"), attrs.BaseTitle)
		assert.Equal(
			t,
			model.Episodes{}.AddEpisode(1, 1).AddEpisode(1, 2).AddEpisode(1, 3),
			attrs.Episodes,
		)
	})

	t.Run("parses CJK episode and language tags", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "【字幕组】【4月新番】葬送的芙莉莲 第05集 [1080p][CHS].mp4", //nolint:gosmopolitan
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mp4"),
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), attrs.ContentType)
		assert.Equal(t, model.NewNullString("葬送的芙莉莲"), attrs.BaseTitle) //nolint:gosmopolitan
		assert.Equal(t, model.Episodes{}.AddEpisode(1, 5), attrs.Episodes)
		assert.Contains(t, attrs.Languages, model.Language("zh"))
	})

	t.Run("parses multi-language season keywords", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "La.Casa.de.Papel.Temporada.1.1080p.NF.WEB-DL.mkv",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mkv"),
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeTvShow), attrs.ContentType)
		assert.Equal(t, model.NewNullString("La Casa de Papel"), attrs.BaseTitle)
		assert.Equal(t, model.Episodes{}.AddSeason(1), attrs.Episodes)
	})

	t.Run("does not misclassify movie sequel with year as anime episode", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "Spider-Man - 2 (2004) 1080p.mkv",
			FilesStatus: model.FilesStatusSingle,
			Extension:   model.NewNullString("mkv"),
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), attrs.ContentType)
		assert.True(t, attrs.BaseTitle.Valid)
		assert.Equal(t, model.Year(2004), attrs.Date.Year)
		assert.Empty(t, attrs.Episodes)
	})

	t.Run("infers languages from subtitle files without matching title words", func(t *testing.T) {
		t.Parallel()

		attrs, err := ParseVideoContent(model.Torrent{
			Name:        "The French Connection (1971) 1080p",
			FilesStatus: model.FilesStatusMulti,
			Files: []model.TorrentFile{
				{Path: "The.French.Connection.1971.1080p.mkv"},
				{Path: "Subs/en.srt"},
				{Path: "Subs/pt-BR.ass"},
			},
		}, classification.Result{})
		require.NoError(t, err)
		assert.Equal(t, model.NewNullContentType(model.ContentTypeMovie), attrs.ContentType)
		assert.Equal(t, model.Languages{
			model.Language("en"): {},
			model.Language("pt"): {},
		}, attrs.Languages)
		assert.True(t, attrs.LanguageMulti)
	})
}
