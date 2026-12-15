package fts

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lexer"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/maps"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TsvectorWeight rune

const (
	TsvectorWeightA TsvectorWeight = 'A'
	TsvectorWeightB TsvectorWeight = 'B'
	TsvectorWeightC TsvectorWeight = 'C'
	TsvectorWeightD TsvectorWeight = 'D'

	// PostgreSQL tsvector limits (src/include/tsearch/ts_type.h):
	// MAXSTRLEN = (1<<20) - 1 = 1,048,575 bytes total, 2046 bytes per lexeme,
	// MAXENTRYPOS = 16383 max position value, 256 max positions per lexeme.
	MaxLexemeBytes        = 2046
	MaxTsvectorPosition   = 16383
	MaxPositionsPerLexeme = 256
	// MaxTsvectorBytes leaves headroom below PostgreSQL's 1,048,575-byte hard limit.
	MaxTsvectorBytes = 900_000
)

type TsvectorLabel struct {
	Position int
	Weight   TsvectorWeight
}

type Tsvector map[string]map[int]TsvectorWeight

func (v Tsvector) Copy() Tsvector {
	c := Tsvector{}
	for lexeme, labels := range v {
		c[lexeme] = make(map[int]TsvectorWeight)
		for pos, weight := range labels {
			c[lexeme][pos] = weight
		}
	}

	return c
}

func (v Tsvector) String() string {
	entries := make([]maps.MapEntry[string, []TsvectorLabel], 0, len(v))

	for lexeme, labelsMap := range v {
		n := len(labelsMap)
		if n == 0 {
			n = 1
		}

		labels := make([]TsvectorLabel, 0, n)
		if len(labelsMap) == 0 {
			labels = append(labels, TsvectorLabel{0, TsvectorWeightD})
		} else {
			for pos, weight := range labelsMap {
				labels = append(labels, TsvectorLabel{pos, weight})
			}

			sort.Slice(labels, func(i, j int) bool {
				return labels[i].Position < labels[j].Position
			})
		}

		entries = append(entries, maps.MapEntry[string, []TsvectorLabel]{
			Key:   lexeme,
			Value: labels,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Key < entries[j].Key
	})

	parts := make([]string, 0, len(entries))

	for _, entry := range entries {
		var labels []string

		for _, l := range entry.Value {
			if l.Position == 0 {
				continue
			}

			label := fmt.Sprintf("%d", l.Position)
			if l.Weight != TsvectorWeightD {
				label += string(l.Weight)
			}

			labels = append(labels, label)
		}

		part := quoteLexeme(entry.Key, true)
		if len(labels) > 0 {
			part = fmt.Sprintf("%s:%s", part, strings.Join(labels, ","))
		}

		parts = append(parts, part)
	}

	return strings.Join(parts, " ")
}

func ParseTsvector(str string) (Tsvector, error) {
	l := tsvectorLexer{newLexer(strings.TrimSpace(str))}
	tsv := Tsvector{}

	for !l.IsEOF() {
		word, posWeights, err := l.readTsvPart()
		if err != nil {
			return nil, fmt.Errorf("error at position %d: %w", l.Pos(), err)
		}

		if _, ok := tsv[word]; !ok {
			tsv[word] = make(map[int]TsvectorWeight)
		}

		for _, posWeight := range posWeights {
			tsv[word][posWeight.Position] = posWeight.Weight
		}
	}

	return tsv, nil
}

type tsvectorLexer struct {
	ftsLexer
}

func (l *tsvectorLexer) readTsvPart() (string, []TsvectorLabel, error) {
	lexeme, err := l.readLexeme()
	if err != nil {
		return "", nil, err
	}

	if !l.ReadChar(':') {
		spaces := l.ReadWhile(lexer.IsChar(' '))
		if !l.IsEOF() && len(spaces) == 0 {
			return "", nil, errors.New("unexpected character")
		}

		return lexeme, []TsvectorLabel{}, nil
	}

	labels, err := l.readLabels()
	if err != nil {
		return "", nil, err
	}

	return lexeme, labels, nil
}

func (l *tsvectorLexer) readLexeme() (string, error) {
	if unquoted := l.ReadWhile(lexer.IsWordChar); unquoted != "" {
		return unquoted, nil
	}

	word, err := l.readQuotedString('\'')
	if err != nil {
		return "", err
	}

	if word == "" {
		return "", errors.New("empty quoted string")
	}

	return word, nil
}

func (l *tsvectorLexer) readLabels() ([]TsvectorLabel, error) {
	pos, ok := l.ReadInt()
	if !ok {
		return nil, errors.New("missing position")
	}

	pw := TsvectorLabel{
		Position: pos,
		Weight:   TsvectorWeightD,
	}
	if w, ok := l.ReadIf(isWeight); ok {
		pw.Weight = TsvectorWeight(unicode.ToUpper(w))
	}

	pws := []TsvectorLabel{pw}

	if l.ReadChar(',') {
		rest, err := l.readLabels()
		if err != nil {
			return nil, err
		}

		pws = append(pws, rest...)
	} else if !l.IsEOF() && l.ReadWhile(lexer.IsChar(' ')) == "" {
		return nil, errors.New("unexpected character")
	}

	return pws, nil
}

func isWeight(r rune) bool {
	r = unicode.ToUpper(r)
	return r == 'A' || r == 'B' || r == 'C' || r == 'D'
}

func (v Tsvector) AddText(text string, weight TsvectorWeight) {
	v.AddTexts([]string{text}, weight)
}

// AddTexts tokenizes and appends multiple text blocks in linear time,
// enforcing PostgreSQL lexeme length, position value, and per-lexeme position limits.
func (v Tsvector) AddTexts(texts []string, weight TsvectorWeight) {
	if len(texts) == 0 {
		return
	}

	nextPos := 1

	for _, pls := range v {
		for pos := range pls {
			if pos >= nextPos {
				nextPos = pos + 1
			}
		}
	}

	hasTokens := nextPos > 1

	for _, text := range texts {
		tokens := TokenizeFlat(text)
		if len(tokens) == 0 {
			continue
		}

		if hasTokens {
			nextPos++
		}

		hasTokens = true

		for _, rawLexeme := range tokens {
			lexeme := truncateUTF8(rawLexeme, MaxLexemeBytes)
			if lexeme == "" {
				continue
			}

			pos := min(nextPos, MaxTsvectorPosition)

			labels, ok := v[lexeme]
			if !ok {
				labels = make(map[int]TsvectorWeight)
				v[lexeme] = labels
			}

			if existing, exists := labels[pos]; exists {
				if weight < existing {
					labels[pos] = weight
				}
			} else if len(labels) < MaxPositionsPerLexeme {
				labels[pos] = weight
			}

			if nextPos < MaxTsvectorPosition {
				nextPos++
			}
		}
	}
}

type tsvPriorityEntry struct {
	lexeme     string
	labels     map[int]TsvectorWeight
	bestWeight TsvectorWeight
	minPos     int
	pgBytes    int
}

// Truncate returns a Tsvector guaranteed to fit within PostgreSQL's tsvector byte limit,
// prioritizing higher-weight lexemes (A > B > C > D) and earlier positions.
func (v Tsvector) Truncate(maxBytes int) Tsvector {
	if maxBytes <= 0 || len(v) == 0 {
		return v
	}

	totalBytes := 0
	needsTrim := false

	for lexeme, labels := range v {
		if len(lexeme) > MaxLexemeBytes || len(labels) > MaxPositionsPerLexeme {
			needsTrim = true
		}

		totalBytes += estimateEntryPostgresBytes(lexeme, len(labels))
	}

	if !needsTrim && totalBytes <= maxBytes {
		return v
	}

	entries := make([]tsvPriorityEntry, 0, len(v))

	for rawLexeme, rawLabels := range v {
		lexeme := truncateUTF8(rawLexeme, MaxLexemeBytes)
		if lexeme == "" {
			continue
		}

		labels := clampLabels(rawLabels)
		bestWeight := TsvectorWeightD
		minPos := MaxTsvectorPosition

		for pos, w := range labels {
			if w < bestWeight {
				bestWeight = w
			}

			if pos < minPos {
				minPos = pos
			}
		}

		entries = append(entries, tsvPriorityEntry{
			lexeme:     lexeme,
			labels:     labels,
			bestWeight: bestWeight,
			minPos:     minPos,
			pgBytes:    estimateEntryPostgresBytes(lexeme, len(labels)),
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].bestWeight != entries[j].bestWeight {
			return entries[i].bestWeight < entries[j].bestWeight
		}

		if entries[i].minPos != entries[j].minPos {
			return entries[i].minPos < entries[j].minPos
		}

		return entries[i].lexeme < entries[j].lexeme
	})

	result := make(Tsvector, len(entries))
	usedBytes := 0

	for _, entry := range entries {
		if existing, exists := result[entry.lexeme]; exists {
			mergeLabels(existing, entry.labels)
			continue
		}

		if usedBytes+entry.pgBytes > maxBytes {
			continue
		}

		result[entry.lexeme] = entry.labels
		usedBytes += entry.pgBytes
	}

	return result
}

func estimateEntryPostgresBytes(lexeme string, numPositions int) int {
	// PostgreSQL stores each lexeme's string bytes (2-byte aligned when positions are present)
	// plus uint16 count and uint16 per position entry.
	size := len(lexeme)
	if numPositions > 0 {
		if size%2 == 1 {
			size++
		}

		size += 2 + 2*min(numPositions, MaxPositionsPerLexeme)
	}

	return size
}

func clampLabels(raw map[int]TsvectorWeight) map[int]TsvectorWeight {
	if len(raw) == 0 {
		return map[int]TsvectorWeight{}
	}

	if len(raw) <= MaxPositionsPerLexeme {
		out := make(map[int]TsvectorWeight, len(raw))

		for pos, w := range raw {
			clampedPos := min(pos, MaxTsvectorPosition)
			if existing, ok := out[clampedPos]; !ok || w < existing {
				out[clampedPos] = w
			}
		}

		return out
	}

	labels := make([]TsvectorLabel, 0, len(raw))

	for pos, w := range raw {
		labels = append(labels, TsvectorLabel{Position: min(pos, MaxTsvectorPosition), Weight: w})
	}

	sort.Slice(labels, func(i, j int) bool {
		if labels[i].Weight != labels[j].Weight {
			return labels[i].Weight < labels[j].Weight
		}

		return labels[i].Position < labels[j].Position
	})

	out := make(map[int]TsvectorWeight, MaxPositionsPerLexeme)

	for _, l := range labels {
		if _, ok := out[l.Position]; ok {
			continue
		}

		if len(out) >= MaxPositionsPerLexeme {
			break
		}

		out[l.Position] = l.Weight
	}

	return out
}

func mergeLabels(dst, src map[int]TsvectorWeight) {
	for pos, w := range src {
		if existing, ok := dst[pos]; ok {
			if w < existing {
				dst[pos] = w
			}
		} else if len(dst) < MaxPositionsPerLexeme {
			dst[pos] = w
		}
	}
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}

	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}

	return s[:cut]
}

var nonWordChar = regexp.MustCompile(`\W`)

func quoteLexeme(str string, force bool) string {
	if force || nonWordChar.MatchString(str) {
		str = "'" + strings.ReplaceAll(str, "'", "''") + "'"
	}

	return str
}

func (v *Tsvector) Scan(val interface{}) error {
	if val == nil {
		return nil
	}

	str, ok := val.(string)
	if !ok {
		return errors.New("invalid type")
	}

	parsed, err := ParseTsvector(str)
	if err != nil {
		return err
	}

	*v = parsed

	return nil
}

func (Tsvector) Value() (driver.Value, error) {
	return nil, errors.New("cannot get value")
}

func (Tsvector) GormDataType() string {
	return "tsvector"
}

func (v Tsvector) GormValue(context.Context, *gorm.DB) clause.Expr {
	return clause.Expr{
		SQL:  "?::tsvector",
		Vars: []interface{}{v.Truncate(MaxTsvectorBytes).String()},
	}
}
