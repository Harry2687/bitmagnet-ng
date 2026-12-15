package fts

import (
	"strings"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lexer"
)

type QueryOptions struct {
	// DefaultWeight restricts un-prefixed query terms to specific PostgreSQL
	// tsvector weight labels (e.g. "A", "C", "D"). Empty matches all weights.
	DefaultWeight string
	// PrefixMatch appends :* to unquoted terms for fast GIN-indexed prefix matching.
	PrefixMatch bool
}

func AppQueryToTsquery(str string) string {
	return AppQueryToTsqueryWithOptions(str, QueryOptions{})
}

func AppQueryToTsqueryWithOptions(str string, opts QueryOptions) string {
	tokens := tokenizeAppQuery(str)

	return appQueryTokensToTsquery(opts, tokens...)
}

// ExtractFileMatchTerms extracts positive search terms from a query string
// that can match torrent file paths (i.e. unscoped terms when defaultWeight
// allows weight D, or terms explicitly scoped to file:/files:).
func ExtractFileMatchTerms(str string, defaultWeight string) []string {
	tokens := tokenizeAppQuery(str)
	seen := make(map[string]struct{})
	terms := make([]string, 0)

	extractFileTermsFromTokens(tokens, defaultWeight, false, seen, &terms)

	return terms
}

func tokenizeAppQuery(str string) []TokenValue {
	l := queryLexer{newLexer(str)}

	var tokens []TokenValue

	for {
		token, ok := l.readQueryToken()
		if !ok {
			break
		}

		tokens = append(tokens, token)
	}

	return tokens
}

type queryLexer struct {
	ftsLexer
}

type Token string

const (
	TokenQuoted      Token = "QUOTED"
	TokenOpenParens  Token = "OPEN_PARENS"
	TokenCloseParens Token = "CLOSE_PARENS"
	TokenOperator    Token = "OPERATOR"
	TokenNegation    Token = "NEGATION"
	TokenPhrase      Token = "PHRASE"
	TokenWildcard    Token = "WILDCARD"
	TokenField       Token = "FIELD"
)

type TokenValue struct {
	StartPos int
	Length   int
	Token    Token
	Value    string
}

type Operator string

const (
	OperatorAnd        Operator = "+"
	OperatorOr         Operator = "|"
	OperatorFollowedBy Operator = "."
)

func fieldPrefixWeight(name string) string {
	switch strings.ToLower(name) {
	case "name", "title":
		return "A"
	case "meta", "group":
		return "C"
	case "file", "files":
		return "D"
	default:
		return ""
	}
}

func (l *queryLexer) readQueryToken() (TokenValue, bool) {
	for {
		if l.IsEOF() {
			return TokenValue{}, false
		}

		start := l.Pos()

		if l.ReadChar('(') {
			return TokenValue{l.Pos(), 1, TokenOpenParens, "("}, true
		}

		if l.ReadChar(')') {
			return TokenValue{l.Pos(), 1, TokenCloseParens, ")"}, true
		}

		if l.ReadChar('&') {
			return TokenValue{l.Pos(), 1, TokenOperator, string(OperatorAnd)}, true
		}

		if l.ReadChar('|') {
			return TokenValue{l.Pos(), 1, TokenOperator, string(OperatorOr)}, true
		}

		if l.ReadChar('.') {
			return TokenValue{l.Pos(), 1, TokenOperator, string(OperatorFollowedBy)}, true
		}

		if l.ReadChar('!') {
			return TokenValue{l.Pos(), 1, TokenNegation, "-"}, true
		}

		if l.ReadChar('*') {
			return TokenValue{l.Pos(), 1, TokenWildcard, "*"}, true
		}

		if quoted, _ := l.readQuotedString('"'); quoted != "" {
			return TokenValue{start, l.Pos() - start, TokenQuoted, quoted}, true
		}

		if phrase := l.ReadWhile(lexer.IsWordChar); phrase != "" {
			if weight := fieldPrefixWeight(phrase); weight != "" && l.ReadChar(':') {
				if next, ok := l.Read(); ok {
					l.Backup()

					if lexer.IsWordChar(next) || next == '"' || next == '(' {
						return TokenValue{start, l.Pos() - start, TokenField, weight}, true
					}
				}
			}

			return TokenValue{start, l.Pos() - start, TokenPhrase, phrase}, true
		}

		l.Read()
	}
}

func formatLexeme(word string, wildcard bool, weight string) string {
	expr := quoteLexeme(word, false)
	if wildcard && weight != "" {
		return expr + ":*" + weight
	}

	if wildcard {
		return expr + ":*"
	}

	if weight != "" {
		return expr + ":" + weight
	}

	return expr
}

func appQueryTokensToTsquery(opts QueryOptions, tokens ...TokenValue) string {
	var parts []string

	i := 0
outer:
	for {
		var (
			operator    Operator
			negated     bool
			fieldWeight string
		)

		for {
			if i >= len(tokens) {
				break outer
			}

			token := tokens[i]
			effectiveWeight := opts.DefaultWeight

			if fieldWeight != "" {
				effectiveWeight = fieldWeight
			}

			hasExplicitWildcard := func() bool {
				return len(tokens) > i+1 && tokens[i+1].Token == TokenWildcard
			}

			addExpr := func(expr string) {
				if len(parts) > 0 {
					switch operator {
					case OperatorOr:
						parts = append(parts, "|")
					case OperatorFollowedBy:
						parts = append(parts, "<->")
					default:
						parts = append(parts, "&")
					}
				}

				if negated {
					parts = append(parts, "!")
				}

				parts = append(parts, expr)
				operator = ""
				negated = false
				fieldWeight = ""
			}

			switch token.Token {
			case TokenOperator:
				operator = Operator(token.Value)
			case TokenNegation:
				negated = true
			case TokenField:
				fieldWeight = token.Value
			case TokenQuoted:
				wildcard := hasExplicitWildcard()
				if wildcard {
					i++
				}

				tokenized := TokenizeFlat(token.Value)
				quotedWords := make([]string, 0, len(tokenized))

				for idx, word := range tokenized {
					w := wildcard && idx == len(tokenized)-1
					quotedWords = append(quotedWords, formatLexeme(word, w, effectiveWeight))
				}

				if len(quotedWords) > 0 {
					addExpr(strings.Join(quotedWords, " <-> "))
				}
			case TokenPhrase:
				wildcard := hasExplicitWildcard()
				if wildcard {
					i++
				}

				applyPrefix := wildcard || opts.PrefixMatch
				tokenized := Tokenize(token.Value)
				phrases := make([]string, 0, len(tokenized))

				for pIdx, phrase := range tokenized {
					quotedWords := make([]string, 0, len(phrase))

					for wIdx, word := range phrase {
						w := applyPrefix && pIdx == len(tokenized)-1 && wIdx == len(phrase)-1
						quotedWords = append(
							quotedWords,
							formatLexeme(word, w, effectiveWeight),
						)
					}

					if len(quotedWords) > 0 {
						phrases = append(phrases, strings.Join(quotedWords, " <-> "))
					}
				}

				if len(phrases) > 0 {
					addExpr(strings.Join(phrases, " & "))
				}
			case TokenOpenParens:
				var parensTokens []TokenValue

				depth := 1

				for j := i + 1; j < len(tokens); j++ {
					if tokens[j].Token == TokenOpenParens {
						depth++
					}

					if tokens[j].Token == TokenCloseParens {
						depth--
						if depth == 0 {
							break
						}
					}

					parensTokens = append(parensTokens, tokens[j])
				}

				i += len(parensTokens)
				nestedOpts := opts
				nestedOpts.DefaultWeight = effectiveWeight
				parensExpr := appQueryTokensToTsquery(nestedOpts, parensTokens...)

				if len(parensExpr) > 0 {
					addExpr("(" + parensExpr + ")")
				}
			}

			i++
		}
	}

	return strings.Join(parts, " ")
}

const maxExtractedFileTerms = 10

func weightIncludesFiles(weight string) bool {
	return weight == "" || strings.Contains(weight, "D")
}

func extractFileTermsFromTokens(
	tokens []TokenValue,
	defaultWeight string,
	parentNegated bool,
	seen map[string]struct{},
	out *[]string,
) {
	var (
		negated     bool
		fieldWeight string
	)

	addTerm := func(raw string) {
		if len(*out) >= maxExtractedFileTerms {
			return
		}

		lower := strings.ToLower(strings.TrimSpace(raw))
		if lower == "" {
			return
		}

		if _, exists := seen[lower]; exists {
			return
		}

		seen[lower] = struct{}{}

		*out = append(*out, lower)
	}

	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		effectiveWeight := defaultWeight

		if fieldWeight != "" {
			effectiveWeight = fieldWeight
		}

		isNegated := parentNegated || negated

		switch token.Token {
		case TokenNegation:
			negated = true
		case TokenField:
			fieldWeight = token.Value
		case TokenOperator, TokenWildcard, TokenCloseParens:
			// Operators and trailing wildcards do not contribute new terms.
		case TokenPhrase:
			if !isNegated && weightIncludesFiles(effectiveWeight) {
				addTerm(token.Value)
			}

			negated = false
			fieldWeight = ""
		case TokenQuoted:
			if !isNegated && weightIncludesFiles(effectiveWeight) {
				for _, word := range splitWordRuns(token.Value) {
					addTerm(word)
				}
			}

			negated = false
			fieldWeight = ""
		case TokenOpenParens:
			var parensTokens []TokenValue

			depth := 1

			for j := i + 1; j < len(tokens); j++ {
				if tokens[j].Token == TokenOpenParens {
					depth++
				}

				if tokens[j].Token == TokenCloseParens {
					depth--
					if depth == 0 {
						break
					}
				}

				parensTokens = append(parensTokens, tokens[j])
			}

			extractFileTermsFromTokens(parensTokens, effectiveWeight, isNegated, seen, out)

			i += len(parensTokens)
			negated = false
			fieldWeight = ""
		}
	}
}

func splitWordRuns(s string) []string {
	l := lexer.NewLexer(s)

	var words []string

	for !l.IsEOF() {
		if word := l.ReadWhile(lexer.IsWordChar); word != "" {
			words = append(words, word)
		} else {
			l.Read()
		}
	}

	return words
}
