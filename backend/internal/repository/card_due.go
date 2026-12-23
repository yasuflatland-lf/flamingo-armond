package repository

import (
	"context"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"

	"backend/internal/domain"
)

func (r *cardRepo) FindDueCardsForUser(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, window domain.LearnWindow, limit int) ([]domain.DueCard, error) {
	return findDueCardsOn(r.db.WithContext(ctx), string(userID), string(cardgroupID), window, limit)
}

func (r *cardRepo) FindPracticeCardsForUser(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, reviewedAfter time.Time, limit int) ([]domain.DueCard, error) {
	return findPracticeCardsOn(r.db.WithContext(ctx), string(userID), string(cardgroupID), reviewedAfter, limit)
}

// Embedding gormCard exposes TableName(), which confuses GORM's schema parser.
type dueCardRow struct {
	ID               string     `gorm:"column:id"`
	CardgroupID      string     `gorm:"column:cardgroup_id"`
	Front            string     `gorm:"column:front"`
	Back             string     `gorm:"column:back"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
	Position         int        `gorm:"column:position"`
	UCSUserID        *string    `gorm:"column:ucs_user_id"`
	UCSCardID        *string    `gorm:"column:ucs_card_id"`
	UCSState         *int       `gorm:"column:ucs_state"`
	UCSDue           *time.Time `gorm:"column:ucs_due"`
	UCSStability     *float64   `gorm:"column:ucs_stability"`
	UCSDifficulty    *float64   `gorm:"column:ucs_difficulty"`
	UCSReps          *int       `gorm:"column:ucs_reps"`
	UCSLapses        *int       `gorm:"column:ucs_lapses"`
	UCSLastReview    *time.Time `gorm:"column:ucs_last_review"`
	UCSScheduledDays *int       `gorm:"column:ucs_scheduled_days"`
	UCSCreatedAt     *time.Time `gorm:"column:ucs_created_at"`
}

const dueCardColumns = `cards.id, cards.cardgroup_id, cards.front, cards.back, cards.created_at, cards.updated_at, cards.position,
            ucs.user_id AS ucs_user_id, ucs.card_id AS ucs_card_id, ucs.state AS ucs_state,
            ucs.due AS ucs_due, ucs.stability AS ucs_stability, ucs.difficulty AS ucs_difficulty,
            ucs.reps AS ucs_reps, ucs.lapses AS ucs_lapses, ucs.last_review AS ucs_last_review,
            ucs.scheduled_days AS ucs_scheduled_days, ucs.created_at AS ucs_created_at`

const dueCardJoin = "LEFT JOIN user_card_fsrs ucs ON ucs.user_id = ? AND ucs.card_id = cards.id"
const reviewOrder = "floor(extract(epoch FROM (?::timestamptz - ucs_last_review)) / 86400) / greatest(ucs_stability, 0.001) ASC, ucs_due ASC, id ASC"
const newCardOrder = "created_at DESC, position DESC, id DESC"

// In go-fsrs, retrievability decreases as elapsed days divided by stability increases.
// dateDiffRaw floors elapsed days and constrainStability clamps stability.
// Separate limits prevent a backlog of new cards from displacing reviews.
// UNION ALL does not guarantee row order.
func findDueCardsOn(db *gorm.DB, userID, cardgroupID string, window domain.LearnWindow, limit int) ([]domain.DueCard, error) {
	userID = coalesceUserIDForJoin(userID)
	if limit <= 0 {
		return []domain.DueCard{}, nil
	}

	const wrapMsg = "repository: card: find due cards"
	const query = `SELECT * FROM (
    SELECT 0 AS bucket, row_number() OVER (ORDER BY ` + reviewOrder + `) AS rn, r.*
    FROM (
        SELECT * FROM (
            SELECT ` + dueCardColumns + `
            FROM cards ` + dueCardJoin + `
            WHERE cards.cardgroup_id = ? AND ucs.due IS NOT NULL AND ucs.due < ?
              AND ucs.last_review < ?
        ) j ORDER BY ` + reviewOrder + ` LIMIT ?
    ) r
    UNION ALL
    SELECT 1 AS bucket, row_number() OVER (ORDER BY ` + newCardOrder + `) AS rn, n.*
    FROM (
        SELECT * FROM (
            SELECT ` + dueCardColumns + `
            FROM cards ` + dueCardJoin + `
            WHERE cards.cardgroup_id = ? AND ucs.due IS NULL
        ) j ORDER BY ` + newCardOrder + ` LIMIT ?
    ) n
) q ORDER BY bucket, rn`
	var rows []dueCardRow
	if err := db.Raw(query,
		window.Now, userID, cardgroupID, window.DueBefore, window.ReviewedBefore, window.Now, limit,
		userID, cardgroupID, limit,
	).Scan(&rows).Error; err != nil {
		return nil, eris.Wrap(err, wrapMsg)
	}
	return dueCardsFromRows(rows, wrapMsg)
}

func findPracticeCardsOn(db *gorm.DB, userID, cardgroupID string, reviewedAfter time.Time, limit int) ([]domain.DueCard, error) {
	userID = coalesceUserIDForJoin(userID)
	if limit <= 0 {
		return []domain.DueCard{}, nil
	}

	const wrapMsg = "repository: card: find practice cards"
	var rows []dueCardRow
	if err := db.Table("cards").
		Select(dueCardColumns).
		Joins(dueCardJoin, userID).
		Where("cards.cardgroup_id = ? AND ucs.last_review >= ?", cardgroupID, reviewedAfter).
		Order("random()").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, wrapMsg)
	}
	return dueCardsFromRows(rows, wrapMsg)
}

// All schedule columns are non-null when ucs_card_id is present.
func dueCardsFromRows(rows []dueCardRow, wrapMsg string) ([]domain.DueCard, error) {
	out := make([]domain.DueCard, len(rows))
	for i, r := range rows {
		c := &domain.Card{
			ID:          r.ID,
			CardgroupID: domain.CardgroupID(r.CardgroupID),
			CardFace: domain.CardFace{
				Front: domain.CardText(r.Front),
				Back:  domain.CardText(r.Back),
			},
			CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
			Position:  r.Position,
		}
		out[i].Card = c
		if r.UCSCardID != nil {
			schedule, err := userCardFSRSToDomain(gormUserCardFSRS{
				UserID:        *r.UCSUserID,
				CardID:        *r.UCSCardID,
				State:         *r.UCSState,
				Due:           *r.UCSDue,
				Stability:     *r.UCSStability,
				Difficulty:    *r.UCSDifficulty,
				Reps:          *r.UCSReps,
				Lapses:        *r.UCSLapses,
				LastReview:    *r.UCSLastReview,
				ScheduledDays: *r.UCSScheduledDays,
				CreatedAt:     *r.UCSCreatedAt,
			})
			if err != nil {
				return nil, eris.Wrap(err, wrapMsg)
			}
			out[i].Schedule = schedule
		}
	}
	return out, nil
}
