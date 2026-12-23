package repository

import (
	"context"
	"errors"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"

	"backend/internal/domain"
)

type gormSwipeRecord struct {
	ID          string    `gorm:"column:id;primaryKey;type:uuid"`
	UserID      string    `gorm:"column:user_id"`
	CardID      string    `gorm:"column:card_id"`
	CardgroupID string    `gorm:"column:cardgroup_id;type:uuid"`
	Rating      int       `gorm:"column:rating"`
	ReviewedAt  time.Time `gorm:"column:reviewed_at"`
	Difficulty  float64   `gorm:"column:difficulty"`
	// All three snapshot columns are NOT NULL.
	PhaseBefore     int16     `gorm:"column:phase_before"`
	StabilityBefore float64   `gorm:"column:stability_before"`
	DueBefore       time.Time `gorm:"column:due_before"`
}

func (gormSwipeRecord) TableName() string { return "swipe_records" }

type SwipeRecordRepository interface {
	TallyReviewsByUser(ctx context.Context, userID string, window domain.ReviewTallyWindow) ([]domain.ReviewTally, error)
	SaveReviewTx(ctx context.Context, tx Tx, review domain.CardReview) error
}

type swipeRecordRepo struct{ db *gorm.DB }

func NewSwipeRecordRepository(db *gorm.DB) SwipeRecordRepository {
	return &swipeRecordRepo{db: db}
}

func (r *swipeRecordRepo) TallyReviewsByUser(ctx context.Context, userID string, window domain.ReviewTallyWindow) ([]domain.ReviewTally, error) {
	const query = `
WITH classified AS (
    SELECT id, rating, difficulty,
           ? AS review_day,
           ? AS due_day,
           reviewed_at >= ? AS in_last30,
           reviewed_at >= ? AS in_last7,
           ? AS known,
           phase_before NOT BETWEEN ? AND ?
               OR difficulty IN ('NaN'::float8, '-Infinity'::float8, 'Infinity'::float8) AS invalid
    FROM swipe_records
    WHERE user_id = ? AND reviewed_at >= ?
)
SELECT to_char(review_day, 'YYYY-MM-DD') AS learn_day,
       in_last30, in_last7, rating, known,
       known AND review_day <= due_day AS on_time,
       count(*) AS count,
       sum(least(1, greatest(0, difficulty / 10))) AS difficulty_sum,
       count(*) FILTER (WHERE invalid) AS invalid_count,
       min(id::text) FILTER (WHERE invalid) AS invalid_id
FROM classified
GROUP BY review_day, in_last30, in_last7, rating, known, on_time`
	var rows []struct {
		domain.ReviewTally
		InvalidCount int
		InvalidID    string
	}
	err := r.db.WithContext(ctx).Raw(query,
		learnDayExpr("reviewed_at"), learnDayExpr("due_before"),
		window.Since30, window.Since7, learnedCardReviewExpr(),
		domain.FSRSPhaseNew, domain.FSRSPhaseRelearning,
		userID, window.Since).Scan(&rows).Error
	if err != nil {
		return nil, eris.Wrap(err, "repository: swipe record: tally reviews")
	}
	out := make([]domain.ReviewTally, 0, len(rows))
	var invalid int
	var example string
	for _, row := range rows {
		if row.InvalidCount > 0 {
			invalid += row.InvalidCount
			example = row.InvalidID
		}
		if !row.Rating.IsValid() {
			return nil, eris.Errorf("repository: swipe record: invalid rating %d", row.Rating)
		}
		out = append(out, row.ReviewTally)
	}
	if invalid > 0 {
		return nil, eris.Errorf("repository: swipe record: %d reviews with invalid phase_before or difficulty (example %s)", invalid, example)
	}
	return out, nil
}

func (r *swipeRecordRepo) SaveReviewTx(ctx context.Context, tx Tx, review domain.CardReview) error {
	if review.Schedule == nil || review.Record == nil {
		return eris.New("repository: swipe record: save review: schedule and record are required")
	}
	const query = `
WITH s AS (
    INSERT INTO user_card_fsrs (user_id, card_id, state, due, stability, difficulty,
                                reps, lapses, last_review, scheduled_days, created_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    ON CONFLICT (user_id, card_id) DO UPDATE SET
        state = EXCLUDED.state, due = EXCLUDED.due,
        stability = EXCLUDED.stability, difficulty = EXCLUDED.difficulty,
        reps = EXCLUDED.reps, lapses = EXCLUDED.lapses,
        last_review = EXCLUDED.last_review, scheduled_days = EXCLUDED.scheduled_days
)
INSERT INTO swipe_records (id, user_id, card_id, cardgroup_id, rating, reviewed_at,
                           difficulty, phase_before, stability_before, due_before)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	f := userCardFSRSToRow(review.Schedule)
	sr := swipeRecordToRow(review.Record)
	if err := tx.conn().WithContext(ctx).Exec(query,
		f.UserID, f.CardID, f.State, f.Due, f.Stability, f.Difficulty, f.Reps, f.Lapses, f.LastReview, f.ScheduledDays, f.CreatedAt,
		sr.ID, sr.UserID, sr.CardID, sr.CardgroupID, sr.Rating, sr.ReviewedAt, sr.Difficulty, sr.PhaseBefore, sr.StabilityBefore, sr.DueBefore,
	).Error; err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return eris.Wrap(err, "repository: swipe record: save review")
	}
	return nil
}

func swipeRecordToRow(sr *domain.SwipeRecord) *gormSwipeRecord {
	return &gormSwipeRecord{
		ID:              sr.ID,
		UserID:          string(sr.UserID),
		CardID:          sr.CardID,
		CardgroupID:     string(sr.CardgroupID),
		Rating:          int(sr.Rating),
		ReviewedAt:      sr.ReviewedAt,
		Difficulty:      sr.DifficultyAfter,
		PhaseBefore:     int16(sr.PhaseBefore),
		StabilityBefore: sr.StabilityBefore,
		DueBefore:       sr.DueBefore,
	}
}
