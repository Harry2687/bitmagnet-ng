package gqlmodel

import q "github.com/bitmagnet-ng/bitmagnet-ng/internal/database/query"

const (
	maxSearchLimit  = uint(500)
	maxSearchOffset = uint(100_000)
)

func nilToZero[T any](ptr *T) T {
	var result T
	if ptr != nil {
		result = *ptr
	}

	return result
}

func clampSearchParams(p q.SearchParams) q.SearchParams {
	if p.Limit.Valid {
		if p.Limit.Uint == 0 {
			p.Limit.Uint = 1
		} else if p.Limit.Uint > maxSearchLimit {
			p.Limit.Uint = maxSearchLimit
		}
	}

	if p.Offset.Valid && p.Offset.Uint > maxSearchOffset {
		p.Offset.Uint = maxSearchOffset
	}

	if p.Page.Valid && p.Page.Uint > 0 {
		effLimit := uint(1)
		if p.Limit.Valid {
			effLimit = p.Limit.Uint
		}

		maxPage := (maxSearchOffset / effLimit) + 1
		if p.Page.Uint > maxPage {
			p.Page.Uint = maxPage
		}
	}

	return p
}
