package repository

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"

	"backend/internal/domain"
	"backend/internal/logging"
)

// Keep the row type private so callers cannot bypass domain conversion.
type gormUserPreference struct {
	UserID                string    `gorm:"column:user_id;primaryKey;type:uuid"`
	LastViewedCardgroupID *string   `gorm:"column:last_viewed_cardgroup_id;type:uuid"`
	LearnDisplayMode      string    `gorm:"column:learn_display_mode"`
	NewCardRatioNum       int       `gorm:"column:new_card_ratio_num"`
	NewCardRatioDen       int       `gorm:"column:new_card_ratio_den"`
	UpdatedAt             time.Time `gorm:"column:updated_at"`
}

func (gormUserPreference) TableName() string { return "user_preferences" }

// Generic logging and metrics rely on ErrNotFound.
// Distinct errors would reveal whether another user's cardgroup exists.
var ErrCardgroupNotFound = errors.Join(
	errors.New("repository: cardgroup not found"),
	ErrNotFound,
)

type UserPreferenceRepository interface {
	FindByUserIDs(ctx context.Context, userIDs []string) ([]*domain.UserPreference, error)
	UpsertLastViewedCardgroup(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID) error
	// Database CHECK constraints protect against direct writes that bypass domain validation.
	UpsertLearnDisplayMode(ctx context.Context, userID domain.UserID, mode string) error
	UpsertNewCardRatio(ctx context.Context, userID domain.UserID, num, den int) error
}

type userPreferenceRepo struct {
	db     *gorm.DB
	logger *slog.Logger
}

func NewUserPreferenceRepository(db *gorm.DB, logger *slog.Logger) UserPreferenceRepository {
	if logger == nil {
		logger = slog.Default()
	}
	return &userPreferenceRepo{db: db, logger: logger}
}

func (r *userPreferenceRepo) FindByUserIDs(ctx context.Context, userIDs []string) ([]*domain.UserPreference, error) {
	// An empty IN list can cause GORM to scan the entire table.
	if len(userIDs) == 0 {
		return []*domain.UserPreference{}, nil
	}
	var rows []gormUserPreference
	if err := r.db.WithContext(ctx).Where("user_id IN ?", userIDs).Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: user preference: find by user_ids")
	}
	out := make([]*domain.UserPreference, len(rows))
	for i := range rows {
		out[i] = toDomainUserPreference(ctx, r.logger, rows[i])
	}
	return out, nil
}

// A concurrent delete between EXISTS and INSERT can trigger a foreign key violation.
func (r *userPreferenceRepo) UpsertLastViewedCardgroup(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID) error {
	sql := `INSERT INTO user_preferences (user_id, last_viewed_cardgroup_id, updated_at)
SELECT ?, ?, now()
WHERE EXISTS (
    SELECT 1 FROM cardgroups WHERE id = ? AND owner_id = ?
)
ON CONFLICT (user_id) DO UPDATE
SET last_viewed_cardgroup_id = EXCLUDED.last_viewed_cardgroup_id,
    updated_at               = EXCLUDED.updated_at`

	res := r.db.WithContext(ctx).Exec(sql, userID, cardgroupID, cardgroupID, userID)
	if res.Error != nil {
		if classified := classifyUserPreferenceCardgroupFKError(res.Error); classified != nil {
			return classified
		}
		return eris.Wrap(res.Error, "repository: user preference: upsert last viewed cardgroup")
	}
	if res.RowsAffected == 0 {
		return ErrCardgroupNotFound
	}
	return nil
}

func classifyUserPreferenceCardgroupFKError(err error) error {
	// SQLSTATE 22P02 is unambiguous only because cardgroupID is the sole client-controlled parameter.
	if pgInvalidTextRepresentation(err) {
		return ErrCardgroupNotFound
	}
	if pgConstraintViolation(err, "23503", "last_viewed_cardgroup_id") {
		return ErrCardgroupNotFound
	}
	return nil
}

func (r *userPreferenceRepo) UpsertLearnDisplayMode(ctx context.Context, userID domain.UserID, mode string) error {
	sql := `INSERT INTO user_preferences (user_id, learn_display_mode, updated_at)
VALUES (?, ?, now())
ON CONFLICT (user_id) DO UPDATE
SET learn_display_mode = EXCLUDED.learn_display_mode,
    updated_at         = EXCLUDED.updated_at`
	res := r.db.WithContext(ctx).Exec(sql, userID, mode)
	if res.Error != nil {
		return eris.Wrap(res.Error, "repository: user preference: upsert learn display mode")
	}
	return nil
}

func (r *userPreferenceRepo) UpsertNewCardRatio(ctx context.Context, userID domain.UserID, num, den int) error {
	sql := `INSERT INTO user_preferences (user_id, new_card_ratio_num, new_card_ratio_den, updated_at)
VALUES (?, ?, ?, now())
ON CONFLICT (user_id) DO UPDATE
SET new_card_ratio_num = EXCLUDED.new_card_ratio_num,
    new_card_ratio_den = EXCLUDED.new_card_ratio_den,
    updated_at         = EXCLUDED.updated_at`
	res := r.db.WithContext(ctx).Exec(sql, userID, num, den)
	if res.Error != nil {
		return eris.Wrap(res.Error, "repository: user preference: upsert new card ratio")
	}
	return nil
}

// Operators need to identify rows with rejected settings.
func toDomainUserPreference(ctx context.Context, logger *slog.Logger, g gormUserPreference) *domain.UserPreference {
	mode, err := domain.ParseLearnDisplayMode(g.LearnDisplayMode)
	if err != nil && g.LearnDisplayMode != "" {
		logging.LogWarn(ctx, logger,
			"repository: user preference: stored learn display mode rejected",
			err,
			slog.String("user_id", g.UserID),
			slog.String("learn_display_mode", g.LearnDisplayMode),
		)
	}
	ratio, err := domain.ParseNewCardRatio(g.NewCardRatioNum, g.NewCardRatioDen)
	if err != nil && (g.NewCardRatioNum != 0 || g.NewCardRatioDen != 0) {
		logging.LogWarn(ctx, logger,
			"repository: user preference: stored new card ratio rejected",
			err,
			slog.String("user_id", g.UserID),
			slog.Int("new_card_ratio_num", g.NewCardRatioNum),
			slog.Int("new_card_ratio_den", g.NewCardRatioDen),
		)
	}
	return &domain.UserPreference{
		UserID:                domain.UserID(g.UserID),
		LastViewedCardgroupID: (*domain.CardgroupID)(g.LastViewedCardgroupID),
		LearnDisplayMode:      mode,
		NewCardRatio:          ratio,
	}
}
