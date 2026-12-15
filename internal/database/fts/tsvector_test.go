package fts_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/fts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTsvector(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input   string
		wantTsv fts.Tsvector
		wantStr string
	}{
		{
			input: " 'a':1A bb:2b 'cc ccc':3C  'dD''Dd''':4D e a bb:5 ",
			wantTsv: fts.Tsvector{
				"a": {
					1: 'A',
				},
				"bb": {
					2: 'B',
					5: 'D',
				},
				"cc ccc": {
					3: 'C',
				},
				"dD'Dd'": {
					4: 'D',
				},
				"e": {},
			},
			wantStr: "'a':1A 'bb':2B,5 'cc ccc':3C 'dD''Dd''':4 'e'",
		},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()

			got, err := fts.ParseTsvector(test.input)

			require.NoError(t, err)
			assert.Equal(t, test.wantTsv, got)
			assert.Equal(t, test.wantStr, got.String())
		})
	}
}

func TestTsvector_AddTextsClampsLexemesAndPositions(t *testing.T) {
	t.Parallel()

	tsv := fts.Tsvector{}
	hugeLexeme := strings.Repeat("a", fts.MaxLexemeBytes+500)
	tsv.AddText(hugeLexeme, fts.TsvectorWeightA)

	require.Len(t, tsv, 1)

	for lexeme := range tsv {
		assert.Len(t, lexeme, fts.MaxLexemeBytes)
		assert.True(t, utf8.ValidString(lexeme))
	}

	// Repeated lexeme stays capped at MaxPositionsPerLexeme.
	repeated := fts.Tsvector{}
	words := make([]string, fts.MaxPositionsPerLexeme+50)

	for i := range words {
		words[i] = "repeat"
	}

	repeated.AddTexts(words, fts.TsvectorWeightD)
	assert.Len(t, repeated["repeat"], fts.MaxPositionsPerLexeme)
}

func TestTsvector_TruncatePreservesHighPriorityWeights(t *testing.T) {
	t.Parallel()

	tsv := fts.Tsvector{}
	tsv.AddText("important title", fts.TsvectorWeightA)
	tsv.AddText("2026", fts.TsvectorWeightB)
	tsv.AddText("1080p webdl", fts.TsvectorWeightC)

	files := make([]string, 500)
	for i := range files {
		files[i] = fmt.Sprintf("directory_%04d/file_segment_%04d_payload.bin", i, i)
	}

	tsv.AddTexts(files, fts.TsvectorWeightD)

	truncated := tsv.Truncate(512)
	assert.Contains(t, truncated, "important")
	assert.Contains(t, truncated, "title")
	assert.Contains(t, truncated, "2026")
	assert.Contains(t, truncated, "1080p")
	assert.Contains(t, truncated, "webdl")
	assert.Less(t, len(truncated), len(tsv))

	// Serialized form must still parse cleanly.
	parsed, err := fts.ParseTsvector(truncated.String())
	require.NoError(t, err)
	assert.Equal(t, truncated, parsed)
}

func TestTsvector_TruncateOversizedLexemePreservesUTF8(t *testing.T) {
	t.Parallel()

	// Build a multi-byte UTF-8 lexeme directly in map exceeding MaxLexemeBytes.
	oversized := strings.Repeat("é", fts.MaxLexemeBytes)
	tsv := fts.Tsvector{
		oversized: {1: fts.TsvectorWeightA},
	}

	truncated := tsv.Truncate(fts.MaxTsvectorBytes)
	require.Len(t, truncated, 1)

	for lexeme := range truncated {
		assert.LessOrEqual(t, len(lexeme), fts.MaxLexemeBytes)
		assert.True(t, utf8.ValidString(lexeme))
	}
}
