package repository

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func pgConstraintViolation(err error, code, constraintSubstr string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && strings.Contains(pgErr.ConstraintName, constraintSubstr)
}

func pgInvalidTextRepresentation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

func isCanonicalUUID(id string) bool {
	// uuid.Validate also accepts braced, hyphenless and urn:uuid: forms.
	return len(id) == 36 && uuid.Validate(id) == nil
}

// The schema names text length checks <table>_<column>_length.
const textLengthConstraintSuffix = "_length"

// A single grapheme can contain unbounded combining marks, and poorly compressible
// text can exceed the index byte limit. Both are input problems users can fix.
type TextLengthViolationError struct {
	Constraint string
	Field      string
}

func (e *TextLengthViolationError) Error() string {
	return "repository: text length constraint violated: " + e.Constraint
}

func classifyCardWriteErr(err error, frontIndex string, first ...func(error) error) error {
	for _, classify := range first {
		if classified := classify(err); classified != nil {
			return classified
		}
	}
	if classified := classifyTextLengthViolation(err); classified != nil {
		return classified
	}
	return classifyFrontIndexRowTooLarge(err, frontIndex)
}

func classifyTextLengthViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		return nil
	}
	field, ok := textLengthConstraintField(pgErr.TableName, pgErr.ConstraintName)
	if !ok {
		return nil
	}
	return &TextLengthViolationError{Constraint: pgErr.ConstraintName, Field: field}
}

// The table name separates the column from the table even when either contains an underscore.
func textLengthConstraintField(table, constraint string) (string, bool) {
	stem, ok := strings.CutSuffix(constraint, textLengthConstraintSuffix)
	if table == "" || !ok {
		return "", false
	}
	field, ok := strings.CutPrefix(stem, table+"_")
	if !ok || field == "" {
		return "", false
	}
	return field, true
}

// PostgreSQL versions use either index_form_tuple or index_form_tuple_context.
const indexFormTupleRoutine = "index_form_tuple"

// The tuple check omits the index name. Only front has variable length among
// the indexed columns on cards and master_cards.
func classifyFrontIndexRowTooLarge(err error, frontIndex string) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "54000" {
		return nil
	}
	// lc_messages can translate the error message.
	named := pgErr.ConstraintName == frontIndex
	indexTuple := pgErr.ConstraintName == "" && strings.HasPrefix(pgErr.Routine, indexFormTupleRoutine)
	if !named && !indexTuple {
		return nil
	}
	return &TextLengthViolationError{Constraint: frontIndex, Field: "front"}
}
