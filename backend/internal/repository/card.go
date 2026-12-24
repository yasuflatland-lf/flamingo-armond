package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/rotisserie/eris"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"backend/internal/domain"
)

const cardsFrontIndex = "uq_cards_cardgroup_front"

// A duplicate proves the row exists, so ErrNotFound would mislead callers.
var ErrCardDuplicateFront = errors.New("repository: card with same front exists in cardgroup")

func classifyCardDuplicateFront(err error) error {
	if pgConstraintViolation(err, "23505", cardsFrontIndex) {
		return ErrCardDuplicateFront
	}
	return nil
}

// The user-preference aggregate already owns ErrCardgroupNotFound.
var ErrCardCardgroupNotFound = errors.Join(
	errors.New("repository: card: cardgroup not found"),
	ErrNotFound,
)

func classifyCardFKError(err error) error {
	if pgConstraintViolation(err, "23503", "cardgroup_id") {
		return ErrCardCardgroupNotFound
	}
	return nil
}

type gormCard struct {
	ID          string    `gorm:"column:id;primaryKey;type:uuid"`
	CardgroupID string    `gorm:"column:cardgroup_id"`
	Front       string    `gorm:"column:front"`
	Back        string    `gorm:"column:back"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;->"`
	Position    int       `gorm:"column:position"`
}

func (gormCard) TableName() string { return "cards" }

type CardUpdate struct {
	Front *domain.CardText
	Back  *domain.CardText
}

type SwipeTarget struct {
	CardID      domain.CardID
	CardgroupID domain.CardgroupID
}

type CardReadRepository interface {
	FindByID(ctx context.Context, id domain.CardID) (*domain.Card, error)
	LockSwipeTargetTx(ctx context.Context, tx Tx, cardID domain.CardID, cardgroupID domain.CardgroupID, ownerID domain.UserID) (SwipeTarget, error)
	FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Card, error)
	FindByCardgroupAndFront(ctx context.Context, cardgroupID domain.CardgroupID, front string) (*domain.Card, error)
	CountMatchingFrontsFold(ctx context.Context, cardgroupID domain.CardgroupID, loweredFronts []string) (int64, error)
}

type CardPageRepository interface {
	FindPageByCardgroup(ctx context.Context, cardgroupID domain.CardgroupID, after *CardCursor, first int, search *string) ([]*domain.Card, error)
	CountByCardgroup(ctx context.Context, cardgroupID domain.CardgroupID, search *string) (int64, error)
}

type CardSessionRepository interface {
	FindDueCardsForUser(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, window domain.LearnWindow, limit int) (domain.LearnQueueCandidates, error)
	FindPracticeCardsForUser(ctx context.Context, userID domain.UserID, cardgroupID domain.CardgroupID, reviewedAfter time.Time, limit int) ([]domain.DueCard, error)
}

type CardWriteRepository interface {
	Create(ctx context.Context, card *domain.Card) error
	Update(ctx context.Context, id domain.CardID, patch CardUpdate) (*domain.Card, error)
	Delete(ctx context.Context, id domain.CardID) error
	DeleteByIDs(ctx context.Context, ownerID domain.UserID, ids []domain.CardID) (int64, error)
	UpsertManyTx(ctx context.Context, tx Tx, cards []*domain.Card) (UpsertManyTxResult, error)
	UpsertManyKeepPositionTx(ctx context.Context, tx Tx, cards []*domain.Card) (UpsertManyTxResult, error)
	FoldFrontCaseToTx(ctx context.Context, tx Tx, cardgroupID domain.CardgroupID, fronts []string) (int64, error)
}

type CardRepository interface {
	CardReadRepository
	CardPageRepository
	CardSessionRepository
	CardWriteRepository
}

type cardRepo struct{ db *gorm.DB }

var (
	_ CardReadRepository    = (*cardRepo)(nil)
	_ CardPageRepository    = (*cardRepo)(nil)
	_ CardSessionRepository = (*cardRepo)(nil)
	_ CardWriteRepository   = (*cardRepo)(nil)
)

func NewCardRepository(db *gorm.DB) CardRepository { return &cardRepo{db: db} }

func (r *cardRepo) FindByID(ctx context.Context, id domain.CardID) (*domain.Card, error) {
	return findCardByID(ctx, r.db, id)
}

func (r *cardRepo) LockSwipeTargetTx(ctx context.Context, tx Tx, cardID domain.CardID, cardgroupID domain.CardgroupID, ownerID domain.UserID) (SwipeTarget, error) {
	const query = `
SELECT c.id, c.cardgroup_id
FROM cards c JOIN cardgroups cg ON cg.id = c.cardgroup_id
WHERE c.id = ? AND cg.id = ? AND cg.owner_id = ?
FOR UPDATE OF c`
	var target SwipeTarget
	err := tx.conn().WithContext(ctx).Raw(query, cardID, cardgroupID, ownerID).Row().Scan(&target.CardID, &target.CardgroupID)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return SwipeTarget{}, err
	}
	if errors.Is(err, sql.ErrNoRows) || pgInvalidTextRepresentation(err) {
		return SwipeTarget{}, ErrNotFound
	}
	if err != nil {
		return SwipeTarget{}, eris.Wrap(err, "repository: card: lock swipe target")
	}
	return target, nil
}

func findCardByID(ctx context.Context, db *gorm.DB, id domain.CardID) (*domain.Card, error) {
	var row gormCard
	err := db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	if err != nil {
		// SQLSTATE 22P02 identifies an invalid ID only if no other client-controlled parameter can cause it.
		if errors.Is(err, gorm.ErrRecordNotFound) || pgInvalidTextRepresentation(err) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, "repository: card: find by id")
	}
	return cardToDomain(row), nil
}

func (r *cardRepo) FindByIDs(ctx context.Context, ids []string) (map[string]*domain.Card, error) {
	if len(ids) == 0 {
		return map[string]*domain.Card{}, nil
	}
	var rows []gormCard
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, eris.Wrap(err, "repository: card: find by ids")
	}
	out := make(map[string]*domain.Card, len(rows))
	for i := range rows {
		card := cardToDomain(rows[i])
		out[string(card.ID)] = card
	}
	return out, nil
}

func (r *cardRepo) Create(ctx context.Context, card *domain.Card) error {
	row := cardToRow(card)
	if err := r.db.WithContext(ctx).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "updated_at"}}}).
		Create(row).Error; err != nil {
		if classified := classifyCardWriteErr(err, cardsFrontIndex, classifyCardDuplicateFront, classifyCardFKError); classified != nil {
			return classified
		}
		return eris.Wrap(err, "repository: card: create")
	}
	card.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *cardRepo) FindByCardgroupAndFront(ctx context.Context, cardgroupID domain.CardgroupID, front string) (*domain.Card, error) {
	var row gormCard
	err := r.db.WithContext(ctx).
		Where("cardgroup_id = ? AND front = ?", cardgroupID, front).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, eris.Wrap(err, "repository: card: find by cardgroup and front")
	}
	return cardToDomain(row), nil
}

func (r *cardRepo) CountMatchingFrontsFold(ctx context.Context, cardgroupID domain.CardgroupID, loweredFronts []string) (int64, error) {
	if len(loweredFronts) == 0 {
		return 0, nil
	}
	var total int64
	// A front repeated across chunks would be counted twice.
	distinct := slices.Compact(slices.Sorted(slices.Values(loweredFronts)))
	for chunk := range slices.Chunk(distinct, bulkStatementChunkRows) {
		var count int64
		if err := r.db.WithContext(ctx).Raw(
			`SELECT COUNT(DISTINCT LOWER(front)) FROM cards
			 WHERE cardgroup_id = ? AND LOWER(front) IN ?`,
			cardgroupID, chunk,
		).Scan(&count).Error; err != nil {
			return 0, eris.Wrap(err, "repository: card: count matching fronts fold")
		}
		total += count
	}
	return total, nil
}

func (r *cardRepo) Update(ctx context.Context, id domain.CardID, patch CardUpdate) (*domain.Card, error) {
	updates := map[string]any{}
	if patch.Front != nil {
		updates["front"] = string(*patch.Front)
	}
	if patch.Back != nil {
		updates["back"] = string(*patch.Back)
	}
	if len(updates) == 0 {
		return r.FindByID(ctx, id)
	}

	res := r.db.WithContext(ctx).Model(&gormCard{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		if classified := classifyCardWriteErr(res.Error, cardsFrontIndex, classifyCardDuplicateFront); classified != nil {
			return nil, classified
		}
		return nil, eris.Wrap(res.Error, "repository: card: update")
	}
	return refetchAfterUpdate(res.RowsAffected, ErrNotFound,
		func() (*domain.Card, error) { return r.FindByID(ctx, id) }, "")
}

func (r *cardRepo) Delete(ctx context.Context, id domain.CardID) error {
	res := r.db.WithContext(ctx).Where("id = ?", id).Delete(&gormCard{})
	if res.Error != nil {
		return eris.Wrap(res.Error, "repository: card: delete")
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *cardRepo) DeleteByIDs(ctx context.Context, ownerID domain.UserID, ids []domain.CardID) (int64, error) {
	// GORM can omit an empty IN clause, risking a mass delete.
	if len(ids) == 0 {
		return 0, nil
	}
	// The subquery is the only ownership check for this deletion.
	res := r.db.WithContext(ctx).
		Where("id IN ? AND cardgroup_id IN (?)", ids,
			r.db.Model(&gormCardgroup{}).Select("id").Where("owner_id = ?", ownerID),
		).
		Delete(&gormCard{})
	if res.Error != nil {
		return 0, eris.Wrap(res.Error, "repository: bulk delete cards")
	}
	return res.RowsAffected, nil
}

func cardToRow(card *domain.Card) *gormCard {
	return &gormCard{
		ID:          string(card.ID),
		CardgroupID: string(card.CardgroupID),
		Front:       string(card.Front),
		Back:        string(card.Back),
		CreatedAt:   card.CreatedAt,
		UpdatedAt:   card.UpdatedAt,
		Position:    card.Position,
	}
}

func cardToDomain(row gormCard) *domain.Card {
	return &domain.Card{
		ID:          domain.CardID(row.ID),
		CardgroupID: domain.CardgroupID(row.CardgroupID),
		CardFace: domain.CardFace{
			Front: domain.CardText(row.Front),
			Back:  domain.CardText(row.Back),
		},
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
		Position:  row.Position,
	}
}
