package usecase

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rotisserie/eris"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/textdic"
	"backend/internal/usecase/ucerr"
)

// Direct struct conversions catch output field mismatches at compile time.
type cardImportResult struct {
	Inserted int64
	Updated  int64
	Errors   []CardImportError
}

// Keeping authorization outside the pipeline makes all access checks visible at each entry point.
type cardImportPipeline[R any] struct {
	now       time.Time
	wrap      string
	process   func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error)
	dedupeKey func(string) string
	newRow    func(front, back domain.CardText, now time.Time) (R, error)
	// GORM panics on upsert if a nil runner supplies a nil transaction handle.
	tx             repository.TxRunner
	upsert         func(ctx context.Context, tx repository.Tx, rows []R) (repository.UpsertManyTxResult, error)
	translateTxErr func(error) error
}

func decodeAndParseImportPayload(
	payload string,
	process func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error),
	wrap string,
) (words []textdic.ParsedWord, parseErrs []textdic.ValidationError, sizeViolation *capViolation, err error) {
	if payload == "" {
		return nil, nil, nil, ucerr.NewValidationError("payload", "payload must not be empty")
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, nil, nil, ucerr.NewValidationError("payload", "payload must be standard base64-encoded text")
	}
	if v := validateImportPayloadSize(len(decoded)); v != nil {
		return nil, nil, v, nil
	}
	if process == nil {
		process = textdic.Process
	}
	words, parseErrs, perr := process(string(decoded))
	if perr != nil {
		return nil, nil, nil, eris.Wrap(perr, wrap+": parse")
	}
	return words, parseErrs, nil, nil
}

type importRow struct {
	line        int
	front, back domain.CardText
}

type importPlan struct {
	rows     []importRow
	warnings []CardImportError
}

func planCardImport(
	payload string,
	process func(string) ([]textdic.ParsedWord, []textdic.ValidationError, error),
	dedupeKey func(string) string,
	wrap string,
) (plan importPlan, rejection *capViolation, err error) {
	words, diagnostics, rejection, err := decodeAndParseImportPayload(payload, process, wrap)
	if err != nil || rejection != nil {
		return importPlan{}, rejection, err
	}
	if len(words) > cardImportParsedRowCap {
		return importPlan{}, &capViolation{Field: "payload", Message: fmt.Sprintf("payload exceeds %d row cap", cardImportParsedRowCap)}, nil
	}
	for _, d := range diagnostics {
		if d.Kind == textdic.SkipKindHard {
			return importPlan{}, &capViolation{Line: d.Line, Field: "payload", Message: d.Message}, nil
		}
	}
	warnings, err := cardImportErrorsFromTextdic(diagnostics)
	if err != nil {
		return importPlan{}, nil, err
	}
	rows := make([]importRow, 0, len(words))
	for _, w := range words {
		front, err := domain.ParseCardFront(w.Front)
		var back domain.CardText
		if err == nil {
			back, err = domain.ParseCardBack(w.Back)
		}
		if err != nil {
			translated := translateCardErr(err)
			v, ok := errors.AsType[*ucerr.ValidationError](translated)
			if !ok {
				return importPlan{}, nil, translated
			}
			warnings = append(warnings, CardImportError{Line: w.Line, Kind: CardImportErrKindInvalidRow, Message: v.Message, Front: w.Front})
			continue
		}
		rows = append(rows, importRow{line: w.Line, front: front, back: back})
	}
	kept, duplicates := dedupeByKey(rows, func(row importRow) string { return dedupeKey(string(row.front)) }, duplicateFrontDiagnostic)
	warnings = append(warnings, duplicates...)
	slices.SortStableFunc(warnings, func(a, b CardImportError) int { return cmp.Compare(a.Line, b.Line) })
	return importPlan{rows: kept, warnings: warnings}, nil, nil
}

func runCardImport[R any](ctx context.Context, payload string, p cardImportPipeline[R]) (cardImportResult, error) {
	plan, rejection, err := planCardImport(payload, p.process, p.dedupeKey, p.wrap)
	if err != nil {
		return cardImportResult{}, err
	}
	if rejection != nil {
		return cardImportResult{}, ucerr.NewValidationError(rejection.Field, rejection.Message)
	}
	if len(plan.rows) == 0 {
		return cardImportResult{Errors: plan.warnings}, nil
	}
	rows := make([]R, 0, len(plan.rows))
	for _, w := range plan.rows {
		row, err := p.newRow(w.front, w.back, p.now)
		if err != nil {
			return cardImportResult{}, translateCardErr(err)
		}
		rows = append(rows, row)
	}

	var result repository.UpsertManyTxResult
	if err := runInTx(ctx, p.tx, func(tx repository.Tx) error {
		r, err := p.upsert(ctx, tx, rows)
		if err != nil {
			return eris.Wrap(err, p.wrap+": repo")
		}
		result = r
		return nil
	}); err != nil {
		if p.translateTxErr != nil {
			if translated := p.translateTxErr(err); translated != nil {
				return cardImportResult{}, translated
			}
		}
		if isContextDone(err) {
			return cardImportResult{}, err
		}
		if translated := translateTextLengthViolation(err); translated != nil {
			return cardImportResult{}, translated
		}
		return cardImportResult{}, eris.Wrap(err, p.wrap+": tx")
	}

	return cardImportResult{Inserted: result.Inserted, Updated: result.Updated, Errors: plan.warnings}, nil
}

func identityKey(front string) string { return front }

func masterFrontKey(front string) string { return domain.CardText(front).MatchKey() }

// The card text grapheme limit does not bound the number of bytes in a grapheme.
const duplicateWarningTextRuneLimit = 100

func truncateDuplicateWarningText(text domain.CardText) string {
	s := string(text)
	count := 0
	for i := range s {
		if count == duplicateWarningTextRuneLimit {
			return s[:i] + "..."
		}
		count++
	}
	return s
}

func duplicateFrontDiagnostic(dropped, survivor importRow) CardImportError {
	return CardImportError{
		Line:    dropped.line,
		Message: fmt.Sprintf("duplicated front (%s) was overridden with the new back (%s)", truncateDuplicateWarningText(dropped.front), truncateDuplicateWarningText(survivor.back)),
		Kind:    CardImportErrKindDuplicate,
		Front:   string(dropped.front),
		Back:    string(dropped.back),
	}
}

// PostgreSQL rejects repeated conflict keys in a single ON CONFLICT DO UPDATE statement (SQLSTATE 21000).
// Conflict keys must match the column type: text for cards.front and citext for master_cards.front.
func dedupeByKey[T any](items []T, key func(T) string, diagnostic func(dropped, survivor T) CardImportError) ([]T, []CardImportError) {
	lastIndex := make(map[string]int, len(items))
	for i, item := range items {
		lastIndex[key(item)] = i
	}
	kept := make([]T, 0, len(items))
	var dropErrors []CardImportError
	for i, item := range items {
		if survivor := lastIndex[key(item)]; survivor != i {
			dropErrors = append(dropErrors, diagnostic(item, items[survivor]))
			continue
		}
		kept = append(kept, item)
	}
	return kept, dropErrors
}
