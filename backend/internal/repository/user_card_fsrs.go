package repository

import (
	"context"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"

	"backend/internal/domain"
)

type gormUserCardFSRS struct {
	UserID        string    `gorm:"column:user_id;primaryKey;type:uuid"`
	CardID        string    `gorm:"column:card_id;primaryKey;type:uuid"`
	State         int       `gorm:"column:state"`
	Due           time.Time `gorm:"column:due"`
	Stability     float64   `gorm:"column:stability"`
	Difficulty    float64   `gorm:"column:difficulty"`
	Reps          int       `gorm:"column:reps"`
	Lapses        int       `gorm:"column:lapses"`
	LastReview    time.Time `gorm:"column:last_review"`
	ScheduledDays int       `gorm:"column:scheduled_days"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (gormUserCardFSRS) TableName() string { return "user_card_fsrs" }

type UserCardFSRSRepository interface {
	FindByUserAndCardIDs(ctx context.Context, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error)
	FindByUserAndCardIDsTx(ctx context.Context, tx Tx, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error)
	TallyMasteryByUser(ctx context.Context, userID domain.UserID) ([]domain.MasteryTally, error)
	ListStrugglingCards(ctx context.Context, userID domain.UserID, limit int) ([]domain.StrugglingCard, error)
	CountCardsByCardgroupForUser(ctx context.Context, userID domain.UserID) (map[domain.CardgroupID]int, error)
}

type userCardFSRSRepo struct{ db *gorm.DB }

func NewUserCardFSRSRepository(db *gorm.DB) UserCardFSRSRepository {
	return &userCardFSRSRepo{db: db}
}

// An invalid ID per group keeps corrupt rows from silently skewing statistics.
func (r *userCardFSRSRepo) TallyMasteryByUser(ctx context.Context, userID domain.UserID) ([]domain.MasteryTally, error) {
	var rows []struct {
		domain.MasteryTally
		InvalidCardID *string
	}
	bounds := domain.MasteryTierBounds
	err := r.db.WithContext(ctx).Raw(`
		SELECT c.cardgroup_id, width_bucket(f.stability, ARRAY[?, ?]::float8[]) AS tier,
		       COUNT(*) AS count,
		       MIN(f.card_id::text) FILTER (WHERE NOT (
		           f.state BETWEEN ? AND ? AND f.stability BETWEEN ? AND ?
		       )) AS invalid_card_id
		FROM user_card_fsrs AS f
		JOIN cards AS c ON c.id = f.card_id
		WHERE f.user_id = ?
		GROUP BY c.cardgroup_id, tier`,
		bounds[0], bounds[1], domain.FSRSPhaseNew, domain.FSRSPhaseRelearning,
		domain.MinStability, domain.MaxStability, userID).Scan(&rows).Error
	if err != nil {
		return nil, eris.Wrap(err, "repository: user card fsrs: tally mastery")
	}
	tallies := make([]domain.MasteryTally, 0, len(rows))
	for _, row := range rows {
		if row.InvalidCardID != nil {
			return nil, eris.Errorf("repository: user card fsrs: invalid phase or stability for card %s", *row.InvalidCardID)
		}
		tallies = append(tallies, row.MasteryTally)
	}
	return tallies, nil
}

// The card ID breaks ties at the cutoff deterministically.
func (r *userCardFSRSRepo) ListStrugglingCards(ctx context.Context, userID domain.UserID, limit int) ([]domain.StrugglingCard, error) {
	cards := make([]domain.StrugglingCard, 0)
	err := r.db.WithContext(ctx).Raw(`
		SELECT card_id, lapses
		FROM user_card_fsrs
		WHERE user_id = ? AND ?
		ORDER BY lapses DESC, stability ASC, card_id ASC
		LIMIT ?`, userID, strugglingExpr(), limit).Scan(&cards).Error
	if err != nil {
		return nil, eris.Wrap(err, "repository: user card fsrs: list struggling cards")
	}
	return cards, nil
}

// Empty decks must be included to distinguish ownership from absence.
func (r *userCardFSRSRepo) CountCardsByCardgroupForUser(ctx context.Context, userID domain.UserID) (map[domain.CardgroupID]int, error) {
	type countRow struct {
		CardgroupID domain.CardgroupID
		Total       int
	}
	var rows []countRow
	err := r.db.WithContext(ctx).
		Table("cardgroups AS cg").
		Select("cg.id AS cardgroup_id, COUNT(c.id) AS total").
		Joins("LEFT JOIN cards c ON c.cardgroup_id = cg.id").
		Where("cg.owner_id = ?", userID).
		Group("cg.id").
		Scan(&rows).Error
	if err != nil {
		return nil, eris.Wrap(err, "repository: user card fsrs: count cards by cardgroup for user")
	}
	out := make(map[domain.CardgroupID]int, len(rows))
	for _, row := range rows {
		out[row.CardgroupID] = row.Total
	}
	return out, nil
}

func (r *userCardFSRSRepo) FindByUserAndCardIDs(ctx context.Context, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error) {
	out, err := findUserCardFSRSByUserAndCardIDs(ctx, r.db, userID, cardIDs)
	if err != nil {
		return nil, eris.Wrap(err, "repository: user card fsrs: find by user and card ids")
	}
	return out, nil
}

func (r *userCardFSRSRepo) FindByUserAndCardIDsTx(ctx context.Context, tx Tx, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error) {
	out, err := findUserCardFSRSByUserAndCardIDs(ctx, tx.conn(), userID, cardIDs)
	if err != nil {
		return nil, eris.Wrap(err, "repository: user card fsrs: find by user and card ids tx")
	}
	return out, nil
}

// An empty IN list can cause GORM to scan the entire table.
// Each caller needs its own error prefix.
func findUserCardFSRSByUserAndCardIDs(ctx context.Context, db *gorm.DB, userID string, cardIDs []string) (map[string]*domain.UserCardFSRS, error) {
	if len(cardIDs) == 0 {
		return map[string]*domain.UserCardFSRS{}, nil
	}
	var rows []gormUserCardFSRS
	if err := db.WithContext(ctx).
		Where("user_id = ? AND card_id IN ?", userID, cardIDs).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rowsToUserCardFSRSMap(rows)
}

func rowsToUserCardFSRSMap(rows []gormUserCardFSRS) (map[string]*domain.UserCardFSRS, error) {
	out := make(map[string]*domain.UserCardFSRS, len(rows))
	for i := range rows {
		ucs, err := userCardFSRSToDomain(rows[i])
		if err != nil {
			return nil, err
		}
		out[string(ucs.CardID)] = ucs
	}
	return out, nil
}

func userCardFSRSToRow(u *domain.UserCardFSRS) *gormUserCardFSRS {
	return &gormUserCardFSRS{
		UserID:        string(u.UserID),
		CardID:        string(u.CardID),
		State:         int(u.State.Phase),
		Due:           u.State.Due,
		Stability:     u.State.Stability,
		Difficulty:    u.State.Difficulty,
		Reps:          u.State.Reps,
		Lapses:        u.State.Lapses,
		LastReview:    u.State.LastReview,
		ScheduledDays: u.State.ScheduledDays,
		CreatedAt:     u.CreatedAt,
	}
}

// The table lacks CHECK constraints, so external edits can introduce invalid values.
// Invalid stability or difficulty on a non-New card can panic the scheduler on the next swipe.
func userCardFSRSToDomain(row gormUserCardFSRS) (*domain.UserCardFSRS, error) {
	state := domain.FSRSPhase(row.State)
	if !state.IsValid() {
		return nil, eris.Errorf("repository: invalid FSRSPhase value %d for card %s", row.State, row.CardID)
	}
	if !domain.IsValidStability(row.Stability) {
		return nil, eris.Errorf("repository: invalid stability value %v for card %s", row.Stability, row.CardID)
	}
	if !domain.IsValidDifficulty(row.Difficulty) {
		return nil, eris.Errorf("repository: invalid difficulty value %v for card %s", row.Difficulty, row.CardID)
	}
	// Converting negative values to uint64 can turn them into huge counts or make Reps wrap to zero on increment.
	if row.Reps < 0 || row.Lapses < 0 || row.ScheduledDays < 0 {
		return nil, eris.Errorf("repository: negative counter for card %s (reps=%d lapses=%d scheduled_days=%d)",
			row.CardID, row.Reps, row.Lapses, row.ScheduledDays)
	}
	return &domain.UserCardFSRS{
		UserID: domain.UserID(row.UserID),
		CardID: domain.CardID(row.CardID),
		State: domain.FSRSState{
			Due:           row.Due,
			Stability:     row.Stability,
			Difficulty:    row.Difficulty,
			ScheduledDays: row.ScheduledDays,
			Reps:          row.Reps,
			Lapses:        row.Lapses,
			Phase:         state,
			LastReview:    row.LastReview,
		},
		CreatedAt: row.CreatedAt,
	}, nil
}
