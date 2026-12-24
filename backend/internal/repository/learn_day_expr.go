package repository

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AT TIME ZONE 'UTC' keeps review and due dates independent of the session time zone.
// Only package-defined literals are safe to interpolate as SQL column names.
func learnDayExpr(column string) clause.Expr {
	return gorm.Expr("(" + column + " AT TIME ZONE 'UTC')::date")
}
