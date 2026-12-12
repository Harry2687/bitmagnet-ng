package model

import "testing"

func TestEpisodesString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		episodes Episodes
		want     string
	}{
		{
			name:     "empty",
			episodes: make(Episodes),
			want:     "",
		},
		{
			name: "single whole season",
			episodes: Episodes{
				1: {},
			},
			want: "S01",
		},
		{
			name: "range of whole seasons",
			episodes: Episodes{
				1: {},
				2: {},
				3: {},
			},
			want: "S01-03",
		},
		{
			name: "single season with episodes",
			episodes: Episodes{
				1: {
					1: {},
					2: {},
				},
			},
			want: "S01E01-02",
		},
		{
			name: "multiple seasons",
			episodes: Episodes{
				1: {
					1: {},
					2: {},
				},
				2: {},
			},
			want: "S01E01-02, S02",
		},
		{
			name: "mixed bag",
			episodes: Episodes{
				1: {},
				2: {},
				3: {},
				5: {
					1: {},
					2: {},
					4: {},
				},
				6: {},
				7: {},
				9: {},
			},
			want: "S01-03, S05E01-02,E04, S06-07, S09",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.episodes.String(); got != tt.want {
				t.Errorf("Episodes.String() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseEpisodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  Episodes
	}{
		{
			input: "S01E02",
			want:  Episodes{}.AddEpisode(1, 2),
		},
		{
			input: "S01E105",
			want:  Episodes{}.AddEpisode(1, 105),
		},
		{
			input: "1x105",
			want:  Episodes{}.AddEpisode(1, 105),
		},
		{
			input: "Temporada 1",
			want:  Episodes{}.AddSeason(1),
		},
		{
			input: "Staffel 2",
			want:  Episodes{}.AddSeason(2),
		},
		{
			input: "Saison 3 Episode 4",
			want:  Episodes{}.AddEpisode(3, 4),
		},
		{
			input: "Stagione 1",
			want:  Episodes{}.AddSeason(1),
		},
		{
			input: "Sezon 2",
			want:  Episodes{}.AddSeason(2),
		},
		{
			input: "Сезон 1 Серия 5",
			want:  Episodes{}.AddEpisode(1, 5),
		},
		{
			input: "Temporada.1.Capitulo.12",
			want:  Episodes{}.AddEpisode(1, 12),
		},
		{
			input: "第2季", //nolint:gosmopolitan
			want:  Episodes{}.AddSeason(2),
		},
		{
			input: "第2季第05集", //nolint:gosmopolitan
			want:  Episodes{}.AddEpisode(2, 5),
		},
		{
			input: "第12話", //nolint:gosmopolitan
			want:  Episodes{}.AddEpisode(1, 12),
		},
		{
			input: "第01-03集", //nolint:gosmopolitan
			want:  Episodes{}.AddEpisode(1, 1).AddEpisode(1, 2).AddEpisode(1, 3),
		},
		{
			input: "2024",
			want:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			got := ParseEpisodes(tt.input)
			if got.String() != tt.want.String() {
				t.Errorf("ParseEpisodes(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
