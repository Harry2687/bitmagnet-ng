package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  Language
	}{
		{
			input: "en",
			want:  Language("en"),
		},
		{
			input: "eng",
			want:  Language("en"),
		},
		{
			input: "English",
			want:  Language("en"),
		},
		{
			input: "moldovan",
			want:  Language("ro"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			lang := ParseLanguage(tt.input)
			assert.Equal(t, tt.want, lang.Language)
			assert.True(t, lang.Valid)
		})
	}
}

func TestInferLanguages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  []Language
	}{
		{
			input: "eng",
			want:  []Language{Language("en")},
		},
		{
			input: "English",
			want:  []Language{Language("en")},
		},
		{
			input: "moldovan",
			want:  []Language{Language("ro")},
		},
		{
			input: "en, eng, English, moldovan",
			want:  []Language{Language("en"), Language("ro")},
		},
		{
			input: "en, eng, English, moldovan, fr",
			want:  []Language{Language("en"), Language("fr"), Language("ro")},
		},
		{
			input: "foo bar en, eng, English, moldovan, fr, French bat bing",
			want:  []Language{Language("en"), Language("fr"), Language("ro")},
		},
		{
			input: "en, eng, English, moldovan, fr, French, fr",
			want:  []Language{Language("en"), Language("fr"), Language("ro")},
		},
		{
			input: "en, eng, English, moldovan, fr, French, fr, fr",
			want:  []Language{Language("en"), Language("fr"), Language("ro")},
		},
		{
			input: "en, eng, English, moldovan, fr, French, fr, fr, fr",
			want:  []Language{Language("en"), Language("fr"), Language("ro")},
		},
		{
			input: "en, eng, English, moldovan, fr, French, fr, fr, fr, fr",
			want:  []Language{Language("en"), Language("fr"), Language("ro")},
		},
		{
			input: "Movie.2024.1080p.VOSTFR.SUBITA.CHS",
			want:  []Language{Language("zh"), Language("fr"), Language("it")},
		},
		{
			input: "Anime.2024.PT-BR.ENGSUB.LEKTOR",
			want:  []Language{Language("en"), Language("pl"), Language("pt")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			langs := InferLanguages(tt.input).Slice()
			assert.Equal(t, tt.want, langs)
		})
	}
}

func TestInferLanguagesFromFiles(t *testing.T) {
	t.Parallel()

	files := []TorrentFile{
		{Path: "Movie.2024.1080p.mkv"},
		{Path: "Subs/Movie.2024.en.srt"},
		{Path: "Subs/Movie.2024.pt-BR.ass"},
		{Path: "Subs/French.vtt"},
	}

	langs := InferLanguagesFromFiles(files).Slice()
	assert.Equal(t, []Language{Language("en"), Language("fr"), Language("pt")}, langs)

	assert.Nil(t, InferLanguagesFromFiles([]TorrentFile{
		{Path: "Lost.in.Translation.2003.1080p.mkv"},
	}))
}
