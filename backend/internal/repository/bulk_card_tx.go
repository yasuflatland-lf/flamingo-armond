package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rotisserie/eris"

	"backend/internal/domain"
)

const upsertParamsPerRow = 6

const upsertRowPlaceholders = "(?, ?, ?, ?, ?, ?)"

// pgx v5 rejects statements with more than 65,535 bind parameters.
const bulkStatementChunkRows = 5000

type UpsertManyTxResult struct {
	Inserted int64
	Updated  int64
}

func (r *cardRepo) UpsertManyTx(ctx context.Context, tx Tx, cards []*domain.Card) (UpsertManyTxResult, error) {
	return r.upsertManyTx(ctx, tx, cards, upsertOverwriteBackAndPosition)
}

func (r *cardRepo) UpsertManyKeepPositionTx(ctx context.Context, tx Tx, cards []*domain.Card) (UpsertManyTxResult, error) {
	return r.upsertManyTx(ctx, tx, cards, upsertOverwriteBack)
}

func (r *cardRepo) upsertManyTx(ctx context.Context, tx Tx, cards []*domain.Card, conflict upsertConflict) (UpsertManyTxResult, error) {
	rows := make([]upsertCardRow, len(cards))
	for i, c := range cards {
		rows[i] = upsertCardRow{
			ID:        string(c.ID),
			GroupID:   string(c.CardgroupID),
			Front:     string(c.Front),
			Back:      string(c.Back),
			Position:  c.Position,
			CreatedAt: c.CreatedAt,
		}
	}
	res, err := upsertManyTx(ctx, tx, rows, "cards", "cardgroup_id", conflict)
	if err != nil {
		if classified := classifyCardWriteErr(err, cardsFrontIndex, classifyCardFKError); classified != nil {
			return UpsertManyTxResult{}, classified
		}
		return UpsertManyTxResult{}, eris.Wrap(err, "repository: card: upsert many")
	}
	return res, nil
}

// Stable IDs preserve FSRS state and swipes. The database owns updated_at [#1112].
// Fronts must be distinct under LOWER so chunks cannot target the same row.
// NOT EXISTS cannot see an exact match committed after the statement snapshot.
func (r *cardRepo) FoldFrontCaseToTx(ctx context.Context, tx Tx, cardgroupID domain.CardgroupID, fronts []string) (int64, error) {
	if len(fronts) == 0 {
		return 0, nil
	}

	var total int64
	for chunk := range slices.Chunk(fronts, bulkStatementChunkRows) {
		n, err := foldFrontCaseChunkTx(ctx, tx, cardgroupID, chunk)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func foldFrontCaseChunkTx(ctx context.Context, tx Tx, cardgroupID domain.CardgroupID, fronts []string) (int64, error) {
	var sb strings.Builder
	sb.WriteString("WITH incoming(front) AS (VALUES ")
	args := make([]any, 0, len(fronts)+1)
	for i, front := range fronts {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("(?)")
		args = append(args, front)
	}
	sb.WriteString(`),
targets AS (
  SELECT DISTINCT ON (LOWER(c.front)) c.id, i.front AS new_front
  FROM cards c
  JOIN incoming i
    ON LOWER(c.front) = LOWER(i.front) AND c.front <> i.front
  WHERE c.cardgroup_id = ?
    AND NOT EXISTS (
      SELECT 1 FROM cards e
      WHERE e.cardgroup_id = c.cardgroup_id AND e.front = i.front
    )
  ORDER BY LOWER(c.front), c.created_at ASC, c.id ASC
)
UPDATE cards SET front = t.new_front FROM targets t WHERE cards.id = t.id`)
	args = append(args, cardgroupID)

	res := tx.conn().WithContext(ctx).Exec(sb.String(), args...)
	if res.Error != nil {
		if errors.Is(res.Error, context.Canceled) || errors.Is(res.Error, context.DeadlineExceeded) {
			return 0, res.Error
		}
		if classified := classifyCardDuplicateFront(res.Error); classified != nil {
			return 0, classified
		}
		return 0, eris.Wrap(res.Error, "repository: card: fold front case")
	}
	return res.RowsAffected, nil
}

type upsertConflict uint8

const (
	upsertOverwriteBackAndPosition upsertConflict = iota
	upsertOverwriteBack
)

type upsertCardRow struct {
	ID        string
	GroupID   string
	Front     string
	Back      string
	Position  int
	CreatedAt time.Time
}

// A single transaction lets a failed chunk roll back earlier chunks.
func upsertManyTx(ctx context.Context, tx Tx, rows []upsertCardRow, tableName, fkColumn string, conflict upsertConflict) (UpsertManyTxResult, error) {
	if len(rows) == 0 {
		return UpsertManyTxResult{}, nil
	}

	// The project forbids falling back to UUID v4 (.claude/rules/go-library-gotchas.md).
	for i := range rows {
		if strings.TrimSpace(rows[i].ID) == "" {
			id, err := uuid.NewV7()
			if err != nil {
				return UpsertManyTxResult{}, eris.Wrap(err, "uuid v7")
			}
			rows[i].ID = id.String()
		}
	}

	var res UpsertManyTxResult
	for chunk := range slices.Chunk(rows, bulkStatementChunkRows) {
		part, err := upsertChunkTx(ctx, tx, chunk, tableName, fkColumn, conflict)
		if err != nil {
			return UpsertManyTxResult{}, err
		}
		res.Inserted += part.Inserted
		res.Updated += part.Updated
	}
	return res, nil
}

func upsertChunkTx(ctx context.Context, tx Tx, rows []upsertCardRow, tableName, fkColumn string, conflict upsertConflict) (UpsertManyTxResult, error) {
	columns := "(id, " + fkColumn + ", front, back, created_at, position)"

	var sb strings.Builder
	sb.WriteString("INSERT INTO ")
	sb.WriteString(tableName)
	sb.WriteString(" ")
	sb.WriteString(columns)
	sb.WriteString(" VALUES ")
	args := make([]any, 0, len(rows)*upsertParamsPerRow)
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(upsertRowPlaceholders)
		args = append(args,
			row.ID,
			row.GroupID,
			row.Front,
			row.Back,
			row.CreatedAt,
			row.Position,
		)
	}
	sb.WriteString("\n        ON CONFLICT (")
	sb.WriteString(fkColumn)
	sb.WriteString(", front)\n        DO UPDATE SET back = EXCLUDED.back")
	if conflict == upsertOverwriteBackAndPosition {
		sb.WriteString(", position = EXCLUDED.position")
	}
	// Checking xmax avoids a second query to distinguish inserts from updates.
	sb.WriteString("\n        RETURNING (xmax = 0) AS inserted")

	type returnedRow struct {
		Inserted bool `gorm:"column:inserted"`
	}
	var returned []returnedRow
	if err := tx.conn().WithContext(ctx).Raw(sb.String(), args...).Scan(&returned).Error; err != nil {
		return UpsertManyTxResult{}, eris.Wrap(err, "upsert many")
	}

	if len(returned) != len(rows) {
		return UpsertManyTxResult{}, eris.Errorf(
			"upsert many: returned %d rows, expected %d",
			len(returned), len(rows),
		)
	}

	var res UpsertManyTxResult
	for _, r := range returned {
		if r.Inserted {
			res.Inserted++
		} else {
			res.Updated++
		}
	}
	return res, nil
}

func listFrontsByGroupTx(ctx context.Context, tx Tx, groupID, tableName, fkColumn string) ([]string, error) {
	var fronts []string
	if err := tx.conn().WithContext(ctx).
		Table(tableName).
		Where(fkColumn+" = ?", groupID).
		Order("front ASC").
		Pluck("front", &fronts).Error; err != nil {
		return nil, eris.Wrap(err, "list fronts by cardgroup")
	}
	return fronts, nil
}

// GORM v2 can drop an empty IN predicate, risking deletion of the entire group.
func deleteByGroupAndFrontsTx(ctx context.Context, tx Tx, groupID string, fronts []string, tableName, fkColumn string) (int64, error) {
	if len(fronts) == 0 {
		return 0, nil
	}
	var total int64
	for chunk := range slices.Chunk(fronts, bulkStatementChunkRows) {
		res := tx.conn().WithContext(ctx).
			Table(tableName).
			Where(fkColumn+" = ? AND front IN ?", groupID, chunk).
			Delete(nil)
		if res.Error != nil {
			return 0, eris.Wrap(res.Error, "delete by cardgroup and fronts")
		}
		total += res.RowsAffected
	}
	return total, nil
}
