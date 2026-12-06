package dao

import (
	"gorm.io/gorm"
)

func ToSQL(db *gorm.DB) string {
	return db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		return tx.Find(&[]interface{}{})
	})
}

type BudgetedCountResult struct {
	Count          int64
	Cost           float64
	BudgetExceeded bool
}

func BudgetedCount(db *gorm.DB, budget float64) (BudgetedCountResult, error) {
	var (
		results []BudgetedCountResult
		err     error
	)

	q := ToSQL(db)
	if budget > 0 {
		err = db.
			Raw("SELECT count, cost, budget_exceeded from budgeted_count(?, ?)", q, budget).
			Find(&results).Error
	} else {
		err = db.
			Raw("SELECT count(*) as count, 0 as cost, false as budget_exceeded from (" + q + ") t").
			Find(&results).Error
	}

	if err != nil || len(results) == 0 {
		return BudgetedCountResult{}, err
	}

	return results[0], nil
}
