package repository

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"backend/internal/domain"
)

// Only package-defined literals are safe to interpolate as SQL column names.
// PostgreSQL ranks NaN above every number, so NaN meets the stability threshold in SQL but not in Go.
func learnedExpr(column string) clause.Expr {
	return gorm.Expr("("+column+" >= ? AND "+column+" <> 'NaN'::float8)", domain.LearnedStabilityDays)
}

func learnedCardReviewExpr() clause.Expr {
	return gorm.Expr("(phase_before = ? AND ?)", domain.FSRSPhaseReview, learnedExpr("stability_before"))
}

func strugglingExpr() clause.Expr {
	return gorm.Expr("(lapses >= ? AND NOT ?)", domain.StrugglingMinLapses, learnedExpr("stability"))
}
