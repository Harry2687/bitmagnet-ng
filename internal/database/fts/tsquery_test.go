package fts_test

import (
	"testing"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/fts"
	"github.com/stretchr/testify/assert"
)

//nolint:gosmopolitan
func TestAppQueryToTsquery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", ""},
		{"1 word", "foo", "foo"},
		{"2 words", "foo Bar", "foo & bar"},
		{"3 words", "foo bar baz", "foo & bar & baz"},
		{
			"quotes, operators, parens, wildcards", "\"make me a \" . (sandwich | panini) !cheese mayo*",
			"make <-> me <-> a <-> (sandwich | panini) & ! cheese & mayo:*",
		},
		{"unmatched quotes", "\"make me a sandwich", "make <-> me <-> a <-> sandwich"},
		{
			"unmatched parens", "\"make me a \" . (sandwich | panini",
			"make <-> me <-> a <-> (sandwich | panini)",
		},
		{"Ukrainian", "зроби мені бутерброд", "zrobi & meni & buterbrod"},
		{"Chinese", "给我做一个三明治", "Gei <-> Wo <-> Zuo <-> Yi <-> Ge <-> San <-> Ming <-> Zhi"},
		{"Arabic", "اصنع لي شطيرة", "'Sn`' & ly & 'shTyr@'"},
		{"Arabic (quoted)", "\"اصنع لي شطيرة\"", "'Sn`' <-> ly <-> 'shTyr@'"},
		{"ampersand prefix", "&eacute;", "eacute"},
		{"inline name field", "name:ubuntu", "ubuntu:A"},
		{"inline title field", "title:\"big buck\"", "big:A <-> buck:A"},
		{"inline file field with wildcard", "file:sub*", "sub:*D"},
		{"inline group field", "group:sparks", "sparks:C"},
		{"inline field with parens", "name:(matrix | reloaded)", "(matrix:A | reloaded:A)"},
		{"inline negated file field", "ubuntu !file:sample", "ubuntu & ! sample:D"},
		{"non-field colon preserved", "Re:Zero 10:30", "re & zero & 10 & 30"},
		{"field word followed by space is plain word", "name: ubuntu", "name & ubuntu"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, fts.AppQueryToTsquery(tt.input))
		})
	}
}

func TestAppQueryToTsqueryWithOptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		opts  fts.QueryOptions
		want  string
	}{
		{
			name:  "default weight A",
			input: "big buck",
			opts:  fts.QueryOptions{DefaultWeight: "A"},
			want:  "big:A & buck:A",
		},
		{
			name:  "default weight D",
			input: "english subtitle",
			opts:  fts.QueryOptions{DefaultWeight: "D"},
			want:  "english:D & subtitle:D",
		},
		{
			name:  "prefix match enabled",
			input: "ubunt desk",
			opts:  fts.QueryOptions{PrefixMatch: true},
			want:  "ubunt:* & desk:*",
		},
		{
			name:  "prefix match keeps quoted phrase exact",
			input: `"big buck" bun`,
			opts:  fts.QueryOptions{PrefixMatch: true},
			want:  "big <-> buck & bun:*",
		},
		{
			name:  "prefix match combined with default weight",
			input: "ubunt",
			opts:  fts.QueryOptions{DefaultWeight: "A", PrefixMatch: true},
			want:  "ubunt:*A",
		},
		{
			name:  "inline prefix overrides default weight",
			input: "ubuntu file:readme",
			opts:  fts.QueryOptions{DefaultWeight: "A", PrefixMatch: true},
			want:  "ubuntu:*A & readme:*D",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, fts.AppQueryToTsqueryWithOptions(tt.input, tt.opts))
		})
	}
}

func TestExtractFileMatchTerms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		input         string
		defaultWeight string
		want          []string
	}{
		{
			name:          "unscoped query extracts positive terms",
			input:         "ubuntu desktop !sample",
			defaultWeight: "",
			want:          []string{"ubuntu", "desktop"},
		},
		{
			name:          "name-only query returns no file terms",
			input:         "name:ubuntu title:linux",
			defaultWeight: "",
			want:          []string{},
		},
		{
			name:          "default weight A ignores unscoped terms but keeps explicit file terms",
			input:         "ubuntu file:readme",
			defaultWeight: "A",
			want:          []string{"readme"},
		},
		{
			name:          "default weight D extracts terms including quoted words",
			input:         `files:"english sub" srt`,
			defaultWeight: "D",
			want:          []string{"english", "sub", "srt"},
		},
		{
			name:          "negated group is excluded",
			input:         "flac !(sample | preview)",
			defaultWeight: "",
			want:          []string{"flac"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, fts.ExtractFileMatchTerms(tt.input, tt.defaultWeight))
		})
	}
}
