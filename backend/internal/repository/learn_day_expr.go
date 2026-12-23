package repository

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"backend/internal/domain"
)

// Only package-defined literals are safe to interpolate as SQL column names.
// The UTC offset keeps review and due dates independent of the session time zone.
func learnDayExpr(column string) clause.Expr {
	return gorm.Expr("(("+column+" AT TIME ZONE 'UTC') + ?::float8 * interval '1 second')::date", domain.LearnDayUTCOffset.Seconds())
}
